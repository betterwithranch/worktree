// Package files handles file operations for worktree setup.
//
// The primary functionality is copying credential files and other assets
// from the main worktree to newly created worktrees.
//
// File Copying
//
// The Copier type handles copying files with support for:
//   - Glob patterns (e.g., "config/*.key")
//   - Directory copying (recursive)
//   - Dry-run mode for previewing operations
//   - Preserving file permissions
//
// Glob Pattern Support
//
// Copy file specifications can include glob patterns:
//   - config/master.key - Single file
//   - config/*.key - All .key files in config/
//   - certs/ - Entire directory
//   - **/*.pem - Recursive pattern matching
//
// Error Handling
//
// The package returns detailed results for each copy operation, allowing
// callers to handle partial failures gracefully. Each CopyResult includes:
//   - Source and destination paths
//   - Success/failure status
//   - Skip reason (if skipped)
//   - Error details (if failed)
//
// Security Considerations
//
// Copied files maintain their original permissions. The package does not
// follow symbolic links to prevent potential security issues.
package files
