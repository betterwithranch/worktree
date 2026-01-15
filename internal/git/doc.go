// Package git provides git worktree and branch management operations.
//
// The package wraps git CLI commands to manage worktrees and branches,
// providing a clean Go interface for the worktree-cli application.
//
// Worktree Management
//
// The WorktreeManager interface handles:
//   - Creating new worktrees (with optional new branches)
//   - Listing existing worktrees
//   - Removing worktrees
//   - Checking if in a git repository
//   - Determining if current directory is main worktree
//
// Branch Management
//
// The BranchManager interface handles:
//   - Checking if branches exist (local or remote)
//   - Creating new branches
//   - Getting current branch name
//
// Worktree Information
//
// The Worktree struct represents a git worktree with:
//   - Path: Filesystem path to the worktree
//   - Branch: Current branch checked out
//   - Commit: HEAD commit SHA
//   - IsMain: Whether this is the main worktree
//
// Error Handling
//
// Git command failures are wrapped in GitError from the errors package,
// providing context about which operation failed.
package git
