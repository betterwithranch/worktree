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
	"github.com/craigisrael/worktree-cli/internal/env"
	werrors "github.com/craigisrael/worktree-cli/internal/errors"
	"github.com/craigisrael/worktree-cli/internal/files"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ports"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	setupID      int
	setupDryRun  bool
	setupNoSetup bool
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up an existing worktree",
	Long: `Set up an existing worktree with port allocations, environment files,
and run setup commands.

This command should be run from within a linked worktree (not the main worktree).
It will:
  1. Validate worktree support in the branch
  2. Copy credential files from the main worktree
  3. Generate .env.local with calculated port assignments
  4. Run the configured setup commands
  5. Execute the post_create hook if configured

Use --id to specify a specific worktree ID, or one will be suggested automatically.

Use --no-setup to skip setup commands when working with untrusted configs.`,
	RunE: runSetup,
}

func init() {
	setupCmd.Flags().IntVar(&setupID, "id", 0, "Worktree ID for port allocation (1-100)")
	setupCmd.Flags().BoolVar(&setupDryRun, "dry-run", false, "Show what would be done without making changes")
	setupCmd.Flags().BoolVar(&setupNoSetup, "no-setup", false, "Skip setup commands (use with untrusted configs)")
	rootCmd.AddCommand(setupCmd)
}

func runSetup(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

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

	// Check if this is the main worktree (setup should be run from linked worktrees)
	isMain, err := git.IsMainWorktree(ctx, cwd)
	if err != nil {
		return fmt.Errorf("failed to check worktree status: %w", err)
	}
	if isMain {
		return fmt.Errorf("setup should be run from a linked worktree, not the main worktree")
	}

	// Get the main worktree for copying files
	mainWorktree, err := gitMgr.GetMainWorktree(ctx)
	if err != nil {
		return fmt.Errorf("failed to get main worktree: %w", err)
	}

	// Validate worktree support if configured
	if cfg.Validation != nil {
		if err := validateWorktreeSupport(cwd, cfg.Validation); err != nil {
			return err
		}
		writer.Success("Validated worktree support")
	}

	// Determine worktree ID
	worktreeID := setupID
	if worktreeID == 0 {
		// Try to read existing ID from env file first
		existingID, err := readExistingWorktreeID(cwd, cfg)
		if err == nil && existingID > 0 {
			worktreeID = existingID
			writer.Info("Using existing worktree ID: %d", worktreeID)
		} else {
			// Find next available ID
			usedIDs, err := findUsedWorktreeIDs(ctx, gitMgr, cfg)
			if err != nil {
				Logger.Warn("failed to determine used IDs", "error", err)
			}
			worktreeID = findNextAvailableID(usedIDs, cfg.GetMaxWorktrees())
			writer.Info("Assigned worktree ID: %d", worktreeID)
		}
	}

	// Validate ID range
	if worktreeID < 1 || worktreeID > cfg.GetMaxWorktrees() {
		return fmt.Errorf("worktree ID must be between 1 and %d", cfg.GetMaxWorktrees())
	}

	// Calculate port allocations
	calculator := ports.NewCalculator(cfg.Services)
	portVars := calculator.FormatEnvVars(worktreeID)

	if setupDryRun {
		return showSetupDryRun(writer, cfg, mainWorktree.Path, cwd, worktreeID, portVars)
	}

	// Execute setup steps
	return executeSetup(ctx, writer, cfg, mainWorktree.Path, cwd, worktreeID, portVars)
}

func validateWorktreeSupport(worktreePath string, validation *config.Validation) error {
	if validation == nil || validation.File == "" {
		return nil
	}

	filePath := filepath.Join(worktreePath, validation.File)
	content, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &werrors.ValidationError{
				Field:   "validation.file",
				Message: fmt.Sprintf("file %s does not exist", validation.File),
			}
		}
		return fmt.Errorf("failed to read validation file: %w", err)
	}

	if validation.Contains != "" && !strings.Contains(string(content), validation.Contains) {
		return &werrors.ValidationError{
			Field:   "validation.contains",
			Message: fmt.Sprintf("file %s does not contain '%s' - worktree support may not be configured in this branch", validation.File, validation.Contains),
		}
	}

	return nil
}

func readExistingWorktreeID(worktreePath string, cfg *config.Config) (int, error) {
	envPath := filepath.Join(worktreePath, cfg.EnvFiles.WriteTo)
	envFile, err := env.Load(envPath)
	if err != nil {
		return 0, err
	}

	idStr, ok := envFile.Get(cfg.GetWorktreeIDVar())
	if !ok {
		return 0, fmt.Errorf("worktree ID not found")
	}

	return strconv.Atoi(idStr)
}

func findUsedWorktreeIDs(ctx context.Context, gitMgr *git.GitWorktreeManager, cfg *config.Config) ([]int, error) {
	worktrees, err := gitMgr.List(ctx)
	if err != nil {
		return nil, err
	}

	var usedIDs []int
	for _, wt := range worktrees {
		if wt.IsMain {
			continue
		}
		envPath := filepath.Join(wt.Path, cfg.EnvFiles.WriteTo)
		envFile, err := env.Load(envPath)
		if err != nil {
			continue
		}
		if idStr, ok := envFile.Get(cfg.GetWorktreeIDVar()); ok {
			if id, err := strconv.Atoi(idStr); err == nil {
				usedIDs = append(usedIDs, id)
			}
		}
	}

	return usedIDs, nil
}

func findNextAvailableID(usedIDs []int, maxID int) int {
	usedMap := make(map[int]bool)
	for _, id := range usedIDs {
		usedMap[id] = true
	}

	for i := 1; i <= maxID; i++ {
		if !usedMap[i] {
			return i
		}
	}

	return maxID + 1 // Will be caught by validation
}

func showSetupDryRun(writer *ui.Writer, cfg *config.Config, mainPath, worktreePath string, worktreeID int, portVars map[string]string) error {
	writer.Header("Dry Run - Setup Worktree")
	writer.Println("")

	summary := ui.NewSummaryBox("Setup Configuration")
	summary.AddItem("Worktree ID", strconv.Itoa(worktreeID))
	summary.AddItem("Worktree Path", worktreePath)
	summary.AddItem("Main Worktree", mainPath)
	summary.Render()

	// Show port allocations
	writer.Header("Port Allocations")
	for _, svc := range cfg.Services {
		if port, ok := portVars[svc.EnvVar]; ok {
			writer.Println("  %s (%s): %s", svc.Name, svc.EnvVar, port)
		}
	}
	writer.Println("")

	// Show files to copy
	if len(cfg.CopyFiles) > 0 {
		writer.Header("Files to Copy")
		copier := files.NewCopier(mainPath, worktreePath, false)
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

	// Show env file changes
	writer.Header("Environment File Changes")
	writer.Println("  File: %s", cfg.EnvFiles.WriteTo)
	writer.Println("  Variables to set:")
	writer.Println("    %s=%d", cfg.GetWorktreeIDVar(), worktreeID)
	for key, value := range portVars {
		writer.Println("    %s=%s", key, value)
	}
	if cfg.Docker.ComposeProjectNameVar != "" {
		projectName := strings.ReplaceAll(cfg.Docker.ContainerPrefix, "{project_name}", cfg.ProjectName)
		projectName = strings.ReplaceAll(projectName, "{id}", strconv.Itoa(worktreeID))
		projectName = strings.TrimSuffix(projectName, "-")
		writer.Println("    %s=%s", cfg.Docker.ComposeProjectNameVar, projectName)
	}
	writer.Println("")

	// Show setup commands
	setupCommands := cfg.GetSetupCommands()
	if len(setupCommands) > 0 {
		writer.Header("Setup Commands")
		for i, cmd := range setupCommands {
			writer.Println("  %d. %s", i+1, cmd)
		}
		writer.Println("")
	}

	// Show hooks
	if cfg.Hooks.PostCreate != "" {
		writer.Header("Hooks")
		writer.Println("  post_create: %s", cfg.Hooks.PostCreate)
		writer.Println("")
	}

	return nil
}

func executeSetup(ctx context.Context, writer *ui.Writer, cfg *config.Config, mainPath, worktreePath string, worktreeID int, portVars map[string]string) error {
	// Step 1: Copy credential files
	if len(cfg.CopyFiles) > 0 {
		writer.Info("Copying credential files...")
		copier := files.NewCopier(mainPath, worktreePath, false)
		results, err := copier.Copy(cfg.CopyFiles)
		if err != nil {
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

	// Step 2: Generate environment file
	writer.Info("Generating environment file...")
	if err := generateEnvFile(cfg, worktreePath, worktreeID, portVars); err != nil {
		return &werrors.SetupError{Step: "generate env file", Cause: err}
	}
	writer.Success("Generated %s", cfg.EnvFiles.WriteTo)

	// Step 3: Run setup commands (unless --no-setup is specified)
	setupCommands := cfg.GetSetupCommands()
	if len(setupCommands) > 0 && !setupNoSetup {
		writer.Info("Running setup commands...")
		progress := ui.NewStepProgress(setupCommands)

		for i, cmdStr := range setupCommands {
			progress.StartStep(i)

			if err := runSetupCommand(ctx, worktreePath, cmdStr); err != nil {
				progress.FailStep(err)
				return &werrors.SetupError{
					Step:    fmt.Sprintf("setup command %d", i+1),
					Command: cmdStr,
					Cause:   err,
				}
			}

			progress.CompleteStep()
		}
	} else if len(setupCommands) > 0 && setupNoSetup {
		writer.Info("Skipping setup commands (--no-setup specified)")
	}

	// Step 4: Run post_create hook
	if cfg.Hooks.PostCreate != "" {
		writer.Info("Running post_create hook...")
		hookPath := filepath.Join(worktreePath, cfg.Hooks.PostCreate)
		if err := runHook(ctx, worktreePath, hookPath); err != nil {
			// Hook failure is a warning, not fatal
			writer.Warning("post_create hook failed: %v", err)
		} else {
			writer.Success("Completed post_create hook")
		}
	}

	// Show success summary
	writer.Println("")
	summary := ui.NewSummaryBox("Setup Complete")
	summary.AddItem("Worktree ID", strconv.Itoa(worktreeID))
	summary.AddItem("Directory", worktreePath)
	summary.AddItem("Env File", cfg.EnvFiles.WriteTo)

	// Show ports
	for _, svc := range cfg.Services {
		if port, ok := portVars[svc.EnvVar]; ok {
			summary.AddItem(svc.Name, port)
		}
	}
	summary.Render()

	return nil
}

func generateEnvFile(cfg *config.Config, worktreePath string, worktreeID int, portVars map[string]string) error {
	envPath := filepath.Join(worktreePath, cfg.EnvFiles.WriteTo)

	// Load existing env files (read from multiple sources, merge)
	var readPaths []string
	for _, f := range cfg.EnvFiles.ReadFrom {
		readPaths = append(readPaths, filepath.Join(worktreePath, f))
	}

	envFile, err := env.LoadMultiple(readPaths)
	if err != nil {
		// Not fatal - just start with empty file
		Logger.Debug("failed to load existing env files", "error", err)
		envFile = env.NewFile(envPath)
	}
	envFile.Path = envPath

	// Set worktree ID
	envFile.Set(cfg.GetWorktreeIDVar(), strconv.Itoa(worktreeID))

	// Set port variables
	for key, value := range portVars {
		envFile.Set(key, value)
	}

	// Set Docker compose project name if configured
	if cfg.Docker.ComposeProjectNameVar != "" {
		projectName := strings.ReplaceAll(cfg.Docker.ContainerPrefix, "{project_name}", cfg.ProjectName)
		projectName = strings.ReplaceAll(projectName, "{id}", strconv.Itoa(worktreeID))
		projectName = strings.TrimSuffix(projectName, "-")
		envFile.Set(cfg.Docker.ComposeProjectNameVar, projectName)
	}

	return envFile.Save()
}

func runSetupCommand(ctx context.Context, workDir, cmdStr string) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
	cmd.Dir = workDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	return cmd.Run()
}

func runHook(ctx context.Context, workDir, hookPath string) error {
	// Check if hook file exists
	if _, err := os.Stat(hookPath); os.IsNotExist(err) {
		return fmt.Errorf("hook file not found: %s", hookPath)
	}

	cmd := exec.CommandContext(ctx, hookPath)
	cmd.Dir = workDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
