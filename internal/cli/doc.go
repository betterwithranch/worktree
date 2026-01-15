// Package cli implements the command-line interface for worktree-cli.
//
// The CLI is built using the Cobra library and provides commands for managing
// git worktrees with isolated development environments. Key commands include:
//
//   - init: Initialize a new .worktree.yaml configuration file
//   - create: Create a new worktree with full setup
//   - list: List all worktrees with port assignments
//   - delete: Delete a worktree and clean up resources
//   - setup: Set up an existing worktree
//   - switch: Switch to another worktree
//   - status: Show status of the current worktree
//   - config: Manage worktree configuration
//   - cleanup: Clean up orphaned Docker resources
//   - reservations: Manage port reservations
//
// Global flags available for all commands:
//
//	--config      Path to config file (default: .worktree.yaml)
//	--verbose     Enable debug output
//	--quiet       Suppress non-essential output
//	--json        Output in JSON format
//	--no-color    Disable colored output
package cli
