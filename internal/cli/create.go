package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/craigisrael/worktree-cli/internal/config"
	werrors "github.com/craigisrael/worktree-cli/internal/errors"
	"github.com/craigisrael/worktree-cli/internal/files"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ports"
	"github.com/craigisrael/worktree-cli/internal/rollback"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	createBranch    string
	createID        int
	createDirectory string
	createYes       bool
	createDryRun    bool
	createNoSetup   bool
)

var createCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new worktree with full setup",
	Long: `Create a new git worktree with full environment setup.

This command must be run from the main worktree. It will:
  1. Create a new git worktree (optionally with a new branch)
  2. Copy credential files from the main worktree
  3. Generate .env.local with calculated port assignments
  4. Run the configured setup commands
  5. Execute the post_create hook if configured

Interactive mode (default):
  Prompts for branch name, worktree ID, and directory path.

Non-interactive mode (--yes):
  All parameters must be provided via flags.

Examples:
  # Interactive mode
  worktree create

  # Non-interactive mode
  worktree create --branch feature/new-thing --id 1 --yes

  # Preview what would happen
  worktree create --dry-run`,
	RunE: runCreate,
}

func init() {
	createCmd.Flags().StringVarP(&createBranch, "branch", "b", "", "Branch name to checkout or create")
	createCmd.Flags().IntVar(&createID, "id", 0, "Worktree ID for port allocation (1-100)")
	createCmd.Flags().StringVarP(&createDirectory, "directory", "d", "", "Directory for the new worktree")
	createCmd.Flags().BoolVarP(&createYes, "yes", "y", false, "Skip confirmation prompts")
	createCmd.Flags().BoolVar(&createDryRun, "dry-run", false, "Show what would be done without making changes")
	createCmd.Flags().BoolVar(&createNoSetup, "no-setup", false, "Skip setup commands (use with untrusted configs)")
	rootCmd.AddCommand(createCmd)
}

func runCreate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Load configuration
	cfg, err := config.Load(GetConfigFile())
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Get current working directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	// Check if we're in a git repo
	gitMgr := git.NewWorktreeManager("")
	if !gitMgr.IsGitRepo(ctx) {
		return fmt.Errorf("not a git repository")
	}

	// Check if this is the main worktree
	isMain, err := git.IsMainWorktree(ctx, cwd)
	if err != nil {
		return fmt.Errorf("failed to check worktree status: %w", err)
	}
	if !isMain {
		return fmt.Errorf("create must be run from the main worktree")
	}

	// Gather parameters (interactive or from flags)
	params, err := gatherCreateParams(ctx, cmd, cfg, gitMgr, prompter, writer)
	if err != nil {
		return err
	}

	// Dry run mode
	if createDryRun {
		return showCreateDryRun(writer, cfg, cwd, params)
	}

	// Confirm creation
	if !createYes && !quiet {
		confirmed, err := confirmCreate(prompter, params)
		if err != nil {
			return err
		}
		if !confirmed {
			writer.Info("Create cancelled")
			return nil
		}
	}

	// Execute creation with rollback support
	return executeCreate(ctx, writer, cfg, cwd, params)
}

type createParams struct {
	branch      string
	isNewBranch bool
	worktreeID  int
	directory   string
	portVars    map[string]string
	baseBranch  string
}

func gatherCreateParams(ctx context.Context, cmd *cobra.Command, cfg *config.Config, gitMgr *git.GitWorktreeManager, prompter *ui.Prompter, writer *ui.Writer) (*createParams, error) {
	params := &createParams{}

	// Get used worktree IDs
	usedIDs, err := findUsedWorktreeIDs(ctx, gitMgr, cfg)
	if err != nil {
		Logger.Warn("failed to determine used IDs", "error", err)
	}

	// Get current branch for base
	currentBranch, _ := gitMgr.GetCurrentBranch(ctx)
	params.baseBranch = currentBranch

	// Interactive or flag-based branch selection
	if createBranch != "" {
		params.branch = createBranch
		// Check if branch exists
		branchMgr := git.NewBranchManager("")
		exists, _ := branchMgr.Exists(ctx, createBranch)
		params.isNewBranch = !exists
	} else if !createYes {
		// Interactive branch selection
		branches, err := listBranches(ctx)
		if err != nil {
			Logger.Warn("failed to list branches", "error", err)
		}

		branch, isNew, err := prompter.PromptBranch(branches, "")
		if err != nil {
			return nil, fmt.Errorf("branch selection cancelled: %w", err)
		}
		params.branch = branch
		params.isNewBranch = isNew
	} else {
		return nil, fmt.Errorf("--branch is required in non-interactive mode")
	}

	// Worktree ID
	suggestedID := findNextAvailableID(usedIDs, cfg.GetMaxWorktrees())
	if createID != 0 {
		params.worktreeID = createID
	} else if !createYes {
		id, err := prompter.PromptWorktreeID(suggestedID, usedIDs, cfg.GetMaxWorktrees())
		if err != nil {
			return nil, fmt.Errorf("ID selection cancelled: %w", err)
		}
		params.worktreeID = id
	} else {
		params.worktreeID = suggestedID
	}

	// Validate ID
	if params.worktreeID < 1 || params.worktreeID > cfg.GetMaxWorktrees() {
		return nil, fmt.Errorf("worktree ID must be between 1 and %d", cfg.GetMaxWorktrees())
	}

	// Check if ID is already used
	for _, id := range usedIDs {
		if id == params.worktreeID {
			return nil, fmt.Errorf("worktree ID %d is already in use", params.worktreeID)
		}
	}

	// Directory
	defaultDir := expandDirectoryPattern(cfg.GetDirectoryPattern(), cfg.ProjectName, params.worktreeID)
	if createDirectory != "" {
		params.directory = createDirectory
	} else if !createYes {
		dir, err := prompter.PromptDirectory(defaultDir)
		if err != nil {
			return nil, fmt.Errorf("directory selection cancelled: %w", err)
		}
		params.directory = dir
	} else {
		params.directory = defaultDir
	}

	// Calculate port allocations
	calculator := ports.NewCalculator(cfg.Services)
	params.portVars = calculator.FormatEnvVars(params.worktreeID)

	return params, nil
}

func listBranches(ctx context.Context) ([]ui.BranchSelection, error) {
	var branches []ui.BranchSelection

	gitMgr := git.NewWorktreeManager("")

	// Get current branch
	currentBranch, _ := gitMgr.GetCurrentBranch(ctx)

	// Get local branches
	localBranches, err := listLocalBranches(ctx)
	if err != nil {
		return branches, err
	}

	// Get remote branches
	remoteBranches, _ := listRemoteBranches(ctx)

	// Build combined list
	branchMap := make(map[string]*ui.BranchSelection)

	for _, b := range localBranches {
		branchMap[b] = &ui.BranchSelection{
			Name:      b,
			IsLocal:   true,
			IsCurrent: b == currentBranch,
		}
	}

	for _, b := range remoteBranches {
		// Remove origin/ prefix
		name := strings.TrimPrefix(b, "origin/")
		if existing, ok := branchMap[name]; ok {
			existing.IsRemote = true
		} else {
			branchMap[name] = &ui.BranchSelection{
				Name:     name,
				IsRemote: true,
			}
		}
	}

	for _, b := range branchMap {
		branches = append(branches, *b)
	}

	// Sort: current first, then alphabetically
	var sorted []ui.BranchSelection
	for _, b := range branches {
		if b.IsCurrent {
			sorted = append([]ui.BranchSelection{b}, sorted...)
		} else {
			sorted = append(sorted, b)
		}
	}

	return sorted, nil
}

func listLocalBranches(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var branches []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line != "" {
			branches = append(branches, line)
		}
	}
	return branches, nil
}

func listRemoteBranches(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "for-each-ref", "--format=%(refname:short)", "refs/remotes/origin/")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var branches []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line != "" && !strings.HasSuffix(line, "/HEAD") {
			branches = append(branches, line)
		}
	}
	return branches, nil
}

func expandDirectoryPattern(pattern, projectName string, worktreeID int) string {
	result := pattern
	result = strings.ReplaceAll(result, "{project_name}", projectName)
	result = strings.ReplaceAll(result, "{id}", strconv.Itoa(worktreeID))
	return result
}

func confirmCreate(prompter *ui.Prompter, params *createParams) (bool, error) {
	action := "checkout existing"
	if params.isNewBranch {
		action = "create new"
	}

	description := fmt.Sprintf(
		"Will %s branch '%s' in directory '%s' with ID %d",
		action, params.branch, params.directory, params.worktreeID,
	)

	return prompter.PromptConfirm("Create worktree?", description, true)
}

func showCreateDryRun(writer *ui.Writer, cfg *config.Config, mainPath string, params *createParams) error {
	writer.Header("Dry Run - Create Worktree")
	writer.Println("")

	summary := ui.NewSummaryBox("Worktree Configuration")
	summary.AddItem("Branch", params.branch)
	if params.isNewBranch {
		summary.AddItem("Branch Type", "new (from "+params.baseBranch+")")
	} else {
		summary.AddItem("Branch Type", "existing")
	}
	summary.AddItem("Worktree ID", strconv.Itoa(params.worktreeID))
	summary.AddItem("Directory", params.directory)
	summary.Render()

	// Show port allocations
	writer.Header("Port Allocations")
	for _, svc := range cfg.Services {
		if port, ok := params.portVars[svc.EnvVar]; ok {
			writer.Println("  %s (%s): %s", svc.Name, svc.EnvVar, port)
		}
	}
	writer.Println("")

	// Show files to copy
	if len(cfg.CopyFiles) > 0 {
		writer.Header("Files to Copy")
		copier := files.NewCopier(mainPath, params.directory, false)
		results, err := copier.DryRun(cfg.CopyFiles)
		if err != nil {
			writer.Warning("Error analyzing copy files: %v", err)
		} else {
			for _, r := range results {
				if r.Skipped {
					writer.Dim("  [skip] %s (%s)", r.Source, r.SkipReason)
				} else {
					writer.Println("  [copy] %s -> %s", r.Source, r.Destination)
				}
			}
		}
		writer.Println("")
	}

	// Show setup commands
	setupCommands := cfg.GetSetupCommands()
	if len(setupCommands) > 0 {
		writer.Header("Setup Commands")
		for i, cmd := range setupCommands {
			writer.Println("  %d. %s", i+1, cmd)
		}
		writer.Println("")
	}

	return nil
}

func executeCreate(ctx context.Context, writer *ui.Writer, cfg *config.Config, mainPath string, params *createParams) error {
	// Set up rollback stack
	rb := rollback.NewStack(Logger)

	// Step 1: Create git worktree
	writer.Info("Creating git worktree...")
	gitMgr := git.NewWorktreeManager("")

	// Convert to absolute path
	absDir := params.directory
	if !filepath.IsAbs(absDir) {
		var err error
		absDir, err = filepath.Abs(params.directory)
		if err != nil {
			return fmt.Errorf("failed to resolve directory path: %w", err)
		}
	}

	// Check if directory already exists
	if _, err := os.Stat(absDir); err == nil {
		return fmt.Errorf("directory already exists: %s", absDir)
	}

	if err := gitMgr.Add(ctx, absDir, params.branch, params.baseBranch); err != nil {
		return &werrors.GitError{Operation: "worktree add", Cause: err}
	}

	// Register rollback action
	rb.Push(rollback.NewFuncAction("remove worktree", func(ctx context.Context) error {
		return gitMgr.Remove(ctx, absDir, true)
	}))

	writer.Success("Created worktree at %s", absDir)

	// Step 2: Copy credential files
	if len(cfg.CopyFiles) > 0 {
		writer.Info("Copying credential files...")
		copier := files.NewCopier(mainPath, absDir, false)
		results, err := copier.Copy(cfg.CopyFiles)
		if err != nil {
			rb.Execute(ctx)
			return &werrors.SetupError{Step: "copy files", Cause: err}
		}

		for _, r := range results {
			if r.Error != nil {
				writer.Warning("Failed to copy %s: %v", r.Source, r.Error)
			} else if r.Skipped {
				Logger.Debug("skipped copy", "source", r.Source, "reason", r.SkipReason)
			} else {
				Logger.Debug("copied file", "source", r.Source, "dest", r.Destination)
			}
		}
		writer.Success("Copied credential files")
	}

	// Step 3: Generate environment file
	writer.Info("Generating environment file...")
	if err := generateEnvFile(cfg, absDir, params.worktreeID, params.portVars); err != nil {
		rb.Execute(ctx)
		return &werrors.SetupError{Step: "generate env file", Cause: err}
	}
	writer.Success("Generated %s", cfg.EnvFiles.WriteTo)

	// Step 4: Run setup commands (unless --no-setup is specified)
	setupCommands := cfg.GetSetupCommands()
	if len(setupCommands) > 0 && !createNoSetup {
		writer.Info("Running setup commands...")
		progress := ui.NewStepProgress(setupCommands)

		for i, cmdStr := range setupCommands {
			progress.StartStep(i)

			if err := runSetupCommand(ctx, absDir, cmdStr); err != nil {
				progress.FailStep(err)
				rb.Execute(ctx)
				return &werrors.SetupError{
					Step:    fmt.Sprintf("setup command %d", i+1),
					Command: cmdStr,
					Cause:   err,
				}
			}

			progress.CompleteStep()
		}
	} else if len(setupCommands) > 0 && createNoSetup {
		writer.Info("Skipping setup commands (--no-setup specified)")
	}

	// Step 5: Run post_create hook
	if cfg.Hooks.PostCreate != "" {
		writer.Info("Running post_create hook...")
		hookPath := filepath.Join(absDir, cfg.Hooks.PostCreate)
		if err := runHook(ctx, absDir, hookPath); err != nil {
			// Hook failure is a warning, not fatal
			writer.Warning("post_create hook failed: %v", err)
		} else {
			writer.Success("Completed post_create hook")
		}
	}

	// Clear rollback stack on success
	rb.Clear()

	// Show success summary
	writer.Println("")
	summary := ui.NewSummaryBox("Worktree Created Successfully")
	summary.AddItem("Branch", params.branch)
	summary.AddItem("Worktree ID", strconv.Itoa(params.worktreeID))
	summary.AddItem("Directory", absDir)

	// Show ports
	for _, svc := range cfg.Services {
		if port, ok := params.portVars[svc.EnvVar]; ok {
			summary.AddItem(svc.Name, port)
		}
	}
	summary.Render()

	writer.Println("Start with: cd %s", absDir)

	return nil
}
