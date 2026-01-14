package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitWorktreeManager implements WorktreeManager using git commands
type GitWorktreeManager struct {
	// repoPath is the path to the git repository (optional, uses cwd if empty)
	repoPath string
}

// NewWorktreeManager creates a new GitWorktreeManager
func NewWorktreeManager(repoPath string) *GitWorktreeManager {
	return &GitWorktreeManager{repoPath: repoPath}
}

// List returns all worktrees in the repository
func (g *GitWorktreeManager) List(ctx context.Context) ([]Worktree, error) {
	cmd := g.gitCommand(ctx, "worktree", "list", "--porcelain")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list worktrees: %w", err)
	}

	return parseWorktreeList(output)
}

// parseWorktreeList parses the output of 'git worktree list --porcelain'
// Format:
// worktree /path/to/worktree
// HEAD <commit-sha>
// branch refs/heads/branch-name
// <blank line>
func parseWorktreeList(output []byte) ([]Worktree, error) {
	var worktrees []Worktree
	var current Worktree
	isFirst := true

	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			// Empty line marks end of a worktree entry
			if current.Path != "" {
				current.IsMain = isFirst
				worktrees = append(worktrees, current)
				current = Worktree{}
				isFirst = false
			}
			continue
		}

		parts := strings.SplitN(line, " ", 2)
		if len(parts) < 2 {
			// Handle bare worktrees or detached HEAD
			if line == "bare" {
				current.Branch = "(bare)"
			} else if line == "detached" {
				current.Branch = "(detached)"
			}
			continue
		}

		key, value := parts[0], parts[1]
		switch key {
		case "worktree":
			current.Path = value
		case "HEAD":
			current.Commit = value
		case "branch":
			// branch refs/heads/main -> main
			current.Branch = strings.TrimPrefix(value, "refs/heads/")
		}
	}

	// Handle last entry if no trailing newline
	if current.Path != "" {
		current.IsMain = isFirst
		worktrees = append(worktrees, current)
	}

	return worktrees, scanner.Err()
}

// Add creates a new worktree
func (g *GitWorktreeManager) Add(ctx context.Context, path, branch, baseBranch string) error {
	// Check if branch exists
	branchExists, err := g.branchExists(ctx, branch)
	if err != nil {
		return err
	}

	var cmd *exec.Cmd
	if branchExists {
		// Checkout existing branch
		cmd = g.gitCommand(ctx, "worktree", "add", path, branch)
	} else {
		// Create new branch from base
		if baseBranch == "" {
			baseBranch = "HEAD"
		}
		cmd = g.gitCommand(ctx, "worktree", "add", "-b", branch, path, baseBranch)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add worktree: %w: %s", err, string(output))
	}

	return nil
}

// Remove removes a worktree
func (g *GitWorktreeManager) Remove(ctx context.Context, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)

	cmd := g.gitCommand(ctx, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to remove worktree: %w: %s", err, string(output))
	}

	return nil
}

// Prune removes stale worktree entries
func (g *GitWorktreeManager) Prune(ctx context.Context) error {
	cmd := g.gitCommand(ctx, "worktree", "prune")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to prune worktrees: %w: %s", err, string(output))
	}

	return nil
}

// GetMainWorktree returns the main worktree
func (g *GitWorktreeManager) GetMainWorktree(ctx context.Context) (*Worktree, error) {
	worktrees, err := g.List(ctx)
	if err != nil {
		return nil, err
	}

	for _, wt := range worktrees {
		if wt.IsMain {
			return &wt, nil
		}
	}

	return nil, fmt.Errorf("no main worktree found")
}

// GetCurrentBranch returns the current branch name
func (g *GitWorktreeManager) GetCurrentBranch(ctx context.Context) (string, error) {
	cmd := g.gitCommand(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get current branch: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// IsGitRepo checks if the current directory is a git repository
func (g *GitWorktreeManager) IsGitRepo(ctx context.Context) bool {
	cmd := g.gitCommand(ctx, "rev-parse", "--git-dir")
	err := cmd.Run()
	return err == nil
}

// GetRepoRoot returns the root directory of the git repository
func (g *GitWorktreeManager) GetRepoRoot(ctx context.Context) (string, error) {
	cmd := g.gitCommand(ctx, "rev-parse", "--show-toplevel")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get repo root: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// branchExists checks if a branch exists locally or remotely
func (g *GitWorktreeManager) branchExists(ctx context.Context, branch string) (bool, error) {
	// Check local branch
	cmd := g.gitCommand(ctx, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err := cmd.Run(); err == nil {
		return true, nil
	}

	// Check remote branch (origin)
	cmd = g.gitCommand(ctx, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	if err := cmd.Run(); err == nil {
		return true, nil
	}

	return false, nil
}

// gitCommand creates a git command with the repository path set
func (g *GitWorktreeManager) gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	if g.repoPath != "" {
		cmd.Dir = g.repoPath
	}
	return cmd
}

// GitBranchManager implements BranchManager using git commands
type GitBranchManager struct {
	repoPath string
}

// NewBranchManager creates a new GitBranchManager
func NewBranchManager(repoPath string) *GitBranchManager {
	return &GitBranchManager{repoPath: repoPath}
}

// Exists checks if a branch exists locally
func (g *GitBranchManager) Exists(ctx context.Context, branch string) (bool, error) {
	cmd := g.gitCommand(ctx, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err := cmd.Run(); err != nil {
		// Exit code 1 means branch doesn't exist
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("failed to check branch existence: %w", err)
	}
	return true, nil
}

// ExistsRemote checks if a branch exists on remote (origin)
func (g *GitBranchManager) ExistsRemote(ctx context.Context, branch string) (bool, error) {
	cmd := g.gitCommand(ctx, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("failed to check remote branch existence: %w", err)
	}
	return true, nil
}

// Create creates a new branch from a base
func (g *GitBranchManager) Create(ctx context.Context, branch, baseBranch string) error {
	if baseBranch == "" {
		baseBranch = "HEAD"
	}

	cmd := g.gitCommand(ctx, "branch", branch, baseBranch)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to create branch: %w: %s", err, string(output))
	}

	return nil
}

// Delete deletes a branch
func (g *GitBranchManager) Delete(ctx context.Context, branch string, force bool) error {
	flag := "-d"
	if force {
		flag = "-D"
	}

	cmd := g.gitCommand(ctx, "branch", flag, branch)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to delete branch: %w: %s", err, string(output))
	}

	return nil
}

// gitCommand creates a git command with the repository path set
func (g *GitBranchManager) gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	if g.repoPath != "" {
		cmd.Dir = g.repoPath
	}
	return cmd
}

// IsMainWorktree checks if the given path is the main worktree
func IsMainWorktree(ctx context.Context, path string) (bool, error) {
	// Resolve symlinks and get absolute path
	absPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		absPath, err = filepath.Abs(path)
		if err != nil {
			return false, err
		}
	}

	mgr := NewWorktreeManager(path)
	worktrees, err := mgr.List(ctx)
	if err != nil {
		return false, err
	}

	for _, wt := range worktrees {
		// Resolve symlinks for worktree path as well
		wtAbs, err := filepath.EvalSymlinks(wt.Path)
		if err != nil {
			wtAbs, _ = filepath.Abs(wt.Path)
		}
		if wtAbs == absPath {
			return wt.IsMain, nil
		}
	}

	return false, fmt.Errorf("path %s is not a worktree", path)
}
