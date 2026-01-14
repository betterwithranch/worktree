package git

import (
	"context"
)

// Worktree represents a git worktree
type Worktree struct {
	Path   string // Filesystem path to the worktree
	Branch string // Branch the worktree is on
	Commit string // Current commit SHA
	IsMain bool   // Whether this is the main worktree
}

// WorktreeManager manages git worktrees
type WorktreeManager interface {
	// List returns all worktrees in the repository
	List(ctx context.Context) ([]Worktree, error)

	// Add creates a new worktree
	// path: where to create the worktree
	// branch: branch to checkout (created if doesn't exist)
	// baseBranch: branch to base new branch on (optional, defaults to current)
	Add(ctx context.Context, path, branch, baseBranch string) error

	// Remove removes a worktree
	// force: if true, remove even if there are uncommitted changes
	Remove(ctx context.Context, path string, force bool) error

	// Prune removes stale worktree entries
	Prune(ctx context.Context) error

	// GetMainWorktree returns the main worktree
	GetMainWorktree(ctx context.Context) (*Worktree, error)

	// GetCurrentBranch returns the current branch name
	GetCurrentBranch(ctx context.Context) (string, error)

	// IsGitRepo checks if the current directory is a git repository
	IsGitRepo(ctx context.Context) bool

	// GetRepoRoot returns the root directory of the git repository
	GetRepoRoot(ctx context.Context) (string, error)
}

// BranchManager manages git branches
type BranchManager interface {
	// Exists checks if a branch exists
	Exists(ctx context.Context, branch string) (bool, error)

	// Create creates a new branch from a base
	Create(ctx context.Context, branch, baseBranch string) error

	// Delete deletes a branch
	Delete(ctx context.Context, branch string, force bool) error
}
