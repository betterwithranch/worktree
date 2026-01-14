package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	switchPrintPath bool
)

var switchCmd = &cobra.Command{
	Use:   "switch [name]",
	Short: "Switch to another worktree",
	Long: `Switch to another worktree by name or interactive selection.

If a name is provided, it performs fuzzy matching against worktree names
and branch names. If no name is provided, shows an interactive selection.

The --print-path flag outputs only the path, which can be used with shell
integration to change directories:

  # Add to ~/.zshrc or ~/.bashrc
  wt() { cd "$(worktree switch --print-path "$@")" }

Then use: wt feature  (switches to worktree matching "feature")

Examples:
  worktree switch                  # Interactive selection
  worktree switch feature          # Fuzzy match "feature"
  worktree switch myapp-1          # Switch by name
  worktree switch --print-path 1   # Print path for shell integration`,
	RunE: runSwitch,
	Args: cobra.MaximumNArgs(1),
}

func init() {
	switchCmd.Flags().BoolVar(&switchPrintPath, "print-path", false, "Print the worktree path only (for shell integration)")
	rootCmd.AddCommand(switchCmd)
}

func runSwitch(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Check if we're in a git repo
	gitMgr := git.NewWorktreeManager("")
	if !gitMgr.IsGitRepo(ctx) {
		return fmt.Errorf("not a git repository")
	}

	// Get list of worktrees
	worktrees, err := gitMgr.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list worktrees: %w", err)
	}

	if len(worktrees) == 0 {
		return fmt.Errorf("no worktrees found")
	}

	// Get current directory to exclude current worktree
	cwd, _ := os.Getwd()

	// Try to load config for additional info
	cfg, _ := config.Load(GetConfigFile())

	// Build selection list
	var options []switchOption
	for _, wt := range worktrees {
		// Skip current worktree
		if isSamePath(wt.Path, cwd) {
			continue
		}

		opt := switchOption{
			worktree: wt,
			info:     buildWorktreeInfo(wt, cfg),
		}
		options = append(options, opt)
	}

	if len(options) == 0 {
		return fmt.Errorf("no other worktrees to switch to")
	}

	var selected *switchOption

	if len(args) > 0 {
		// Fuzzy match provided argument
		query := args[0]
		selected = fuzzyMatchWorktree(options, query)
		if selected == nil {
			return fmt.Errorf("no worktree matching '%s'", query)
		}
	} else if switchPrintPath {
		// Print path mode requires an argument
		return fmt.Errorf("worktree name or pattern required with --print-path")
	} else {
		// Interactive selection
		s, err := selectWorktree(prompter, options)
		if err != nil {
			return err
		}
		selected = s
	}

	// Output the path
	if switchPrintPath {
		fmt.Println(selected.worktree.Path)
		return nil
	}

	// Show switch info
	writer.Success("Switch to: %s", selected.info.Name)
	writer.Println("  Branch: %s", selected.info.Branch)
	writer.Println("  Path:   %s", selected.worktree.Path)
	writer.Println("")
	writer.Info("Run: cd %s", selected.worktree.Path)

	return nil
}

type switchOption struct {
	worktree git.Worktree
	info     WorktreeInfo
}

func fuzzyMatchWorktree(options []switchOption, query string) *switchOption {
	query = strings.ToLower(query)

	// First pass: exact name match
	for i, opt := range options {
		if strings.ToLower(opt.info.Name) == query {
			return &options[i]
		}
	}

	// Second pass: exact branch match
	for i, opt := range options {
		if strings.ToLower(opt.info.Branch) == query {
			return &options[i]
		}
	}

	// Third pass: name contains query
	for i, opt := range options {
		if strings.Contains(strings.ToLower(opt.info.Name), query) {
			return &options[i]
		}
	}

	// Fourth pass: branch contains query
	for i, opt := range options {
		if strings.Contains(strings.ToLower(opt.info.Branch), query) {
			return &options[i]
		}
	}

	// Fifth pass: path contains query
	for i, opt := range options {
		if strings.Contains(strings.ToLower(opt.worktree.Path), query) {
			return &options[i]
		}
	}

	return nil
}

func selectWorktree(prompter *ui.Prompter, options []switchOption) (*switchOption, error) {
	labels := make([]string, len(options))
	for i, opt := range options {
		status := ""
		if opt.info.IsMain {
			status = " [main]"
		} else if opt.info.WorktreeID > 0 {
			status = fmt.Sprintf(" [ID: %d]", opt.info.WorktreeID)
		}
		labels[i] = fmt.Sprintf("%s (%s)%s", opt.info.Name, opt.info.Branch, status)
	}

	selected, err := prompter.PromptSelect(
		"Select worktree",
		"Choose a worktree to switch to",
		labels,
	)
	if err != nil {
		return nil, err
	}

	// Find selected option
	for i, label := range labels {
		if label == selected {
			return &options[i], nil
		}
	}

	return nil, fmt.Errorf("invalid selection")
}

func isSamePath(path1, path2 string) bool {
	// Resolve to absolute paths
	abs1, err1 := filepath.Abs(path1)
	abs2, err2 := filepath.Abs(path2)

	if err1 != nil || err2 != nil {
		return path1 == path2
	}

	// Resolve symlinks
	real1, err1 := filepath.EvalSymlinks(abs1)
	real2, err2 := filepath.EvalSymlinks(abs2)

	if err1 != nil || err2 != nil {
		return abs1 == abs2
	}

	return real1 == real2
}
