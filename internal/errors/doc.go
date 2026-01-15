// Package errors defines domain-specific error types for worktree-cli.
//
// The package provides structured error types that wrap underlying errors
// with additional context about the operation that failed. This enables
// better error messages and programmatic error handling.
//
// Error Types
//
//   - ConfigError: Configuration loading or validation failures
//   - GitError: Git command failures (worktree operations, branch operations)
//   - DockerError: Docker command failures (container, network, volume operations)
//   - SetupError: Worktree setup failures (file copy, command execution)
//   - PortError: Port allocation or reservation failures
//
// Error Wrapping
//
// All error types implement the standard error interface and support
// error wrapping via the Unwrap method for use with errors.Is and errors.As.
//
// Example:
//
//	if err := operation(); err != nil {
//	    var gitErr *errors.GitError
//	    if errors.As(err, &gitErr) {
//	        // Handle git-specific error
//	        fmt.Printf("Git operation %s failed: %v\n", gitErr.Operation, gitErr.Cause)
//	    }
//	}
package errors
