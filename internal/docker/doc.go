// Package docker provides Docker CLI integration for worktree management.
//
// The package wraps Docker CLI commands to manage containers, networks, and
// volumes associated with worktrees. It supports both individual operations
// and batch operations for improved performance.
//
// Client Interface
//
// The Client interface defines the contract for Docker operations:
//   - Container management: List, Stop, Remove
//   - Network management: List, Remove
//   - Volume management: List, Remove
//   - Compose integration: Down, IsComposeRunning
//
// Batch Operations
//
// For bulk cleanup operations, the package provides batch methods that execute
// multiple Docker commands efficiently:
//   - StopContainersBatch: Stop multiple containers in one call
//   - RemoveContainersBatch: Remove multiple containers in one call
//   - RemoveNetworksBatch: Remove multiple networks in one call
//   - RemoveVolumesBatch: Remove multiple volumes in one call
//
// Filtering
//
// Containers, networks, and volumes can be filtered by:
//   - Name patterns (regex)
//   - Labels (for compose project matching)
//   - State (running/all for containers)
//
// Error Handling
//
// All operations return domain-specific errors from the errors package,
// wrapping underlying Docker CLI errors with context.
package docker
