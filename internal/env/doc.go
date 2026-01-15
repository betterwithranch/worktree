// Package env handles environment file operations for worktree configuration.
//
// The package provides functionality for:
//   - Loading existing environment files
//   - Merging environment variables from multiple sources
//   - Generating environment files with port assignments
//   - Preserving user comments and formatting
//
// Environment File Format
//
// Environment files follow the standard KEY=VALUE format with support for:
//   - Comments (lines starting with #)
//   - Empty lines for organization
//   - Quoted values for strings with spaces
//
// Port Assignment
//
// When generating environment files for worktrees, the package:
//  1. Loads variables from configured read_from files
//  2. Merges calculated port assignments based on worktree ID
//  3. Adds the WORKTREE_ID variable
//  4. Writes to the configured write_to file
//
// Security Considerations
//
// Environment files are written with restricted permissions (0600) since
// they may contain sensitive configuration values like database passwords
// or API keys.
package env
