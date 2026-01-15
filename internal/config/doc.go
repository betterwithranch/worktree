// Package config handles loading and validation of worktree configuration files.
//
// The configuration is stored in YAML format (.worktree.yaml) and defines:
//   - Project name and settings
//   - Services with port allocations
//   - Environment file configuration
//   - Files to copy from main worktree
//   - Setup commands to run after worktree creation
//   - Docker integration settings
//   - Lifecycle hooks
//
// Configuration Discovery
//
// The package searches for configuration files starting from the current directory
// and walking up to the root. The default filename is .worktree.yaml but can be
// overridden with the --config flag.
//
// Configuration Inheritance
//
// Configurations can extend a base configuration using the "extends" field.
// The base configuration is loaded first, then the extending configuration
// overrides specific values. Path validation ensures extends paths are relative
// and don't traverse too many parent directories.
//
// Validation
//
// The Validate method checks for:
//   - Required fields (project_name, at least one service)
//   - Valid port numbers (1-65535)
//   - Port overflow detection (base_port + max_worktrees)
//   - Hook path security (relative paths only, no directory traversal)
package config
