package errors

import (
	"errors"
	"fmt"
)

// Common sentinel errors
var (
	ErrConfigNotFound = errors.New("config file not found")
	ErrNotInGitRepo   = errors.New("not in a git repository")
	ErrNoWorktrees    = errors.New("no worktrees found")
	ErrWorktreeExists = errors.New("worktree already exists")
	ErrWorktreeInUse  = errors.New("worktree is in use")
	ErrInvalidID      = errors.New("invalid worktree ID")
	ErrMaxWorktrees   = errors.New("maximum number of worktrees reached")
)

// PortInUseError indicates a port is already in use
type PortInUseError struct {
	Port    int
	Service string
	Process string // optional: process using the port
}

func (e *PortInUseError) Error() string {
	if e.Process != "" {
		return fmt.Sprintf("port %d for service %s is in use by %s", e.Port, e.Service, e.Process)
	}
	return fmt.Sprintf("port %d for service %s is already in use", e.Port, e.Service)
}

func (e *PortInUseError) Suggestion() string {
	return fmt.Sprintf("Try a different worktree ID, or stop the process using port %d", e.Port)
}

// ValidationError indicates a configuration or input validation error
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error: %s: %s", e.Field, e.Message)
}

func (e *ValidationError) Suggestion() string {
	return fmt.Sprintf("Check the value of '%s' in your configuration", e.Field)
}

// GitError wraps errors from git operations
type GitError struct {
	Operation string
	Cause     error
}

func (e *GitError) Error() string {
	return fmt.Sprintf("git %s failed: %v", e.Operation, e.Cause)
}

func (e *GitError) Unwrap() error {
	return e.Cause
}

func (e *GitError) Suggestion() string {
	switch e.Operation {
	case "worktree add":
		return "Ensure the target directory doesn't exist and the branch name is valid"
	case "worktree remove":
		return "Ensure the worktree exists and has no uncommitted changes"
	case "worktree list":
		return "Ensure you're in a git repository"
	default:
		return "Check git status and try again"
	}
}

// DockerError wraps errors from Docker operations
type DockerError struct {
	Operation string
	Container string
	Cause     error
}

func (e *DockerError) Error() string {
	if e.Container != "" {
		return fmt.Sprintf("docker %s failed for container %s: %v", e.Operation, e.Container, e.Cause)
	}
	return fmt.Sprintf("docker %s failed: %v", e.Operation, e.Cause)
}

func (e *DockerError) Unwrap() error {
	return e.Cause
}

func (e *DockerError) Suggestion() string {
	return "Ensure Docker is running and you have the necessary permissions"
}

// SetupError indicates a failure during worktree setup
type SetupError struct {
	Step    string
	Command string
	Cause   error
}

func (e *SetupError) Error() string {
	if e.Command != "" {
		return fmt.Sprintf("setup failed at %s (command: %s): %v", e.Step, e.Command, e.Cause)
	}
	return fmt.Sprintf("setup failed at %s: %v", e.Step, e.Cause)
}

func (e *SetupError) Unwrap() error {
	return e.Cause
}

func (e *SetupError) Suggestion() string {
	return "Review the setup command output and fix any issues, then run 'worktree setup' to retry"
}

// RollbackError indicates a failure during rollback
type RollbackError struct {
	OriginalError error
	RollbackCause error
}

func (e *RollbackError) Error() string {
	return fmt.Sprintf("operation failed (%v) and rollback also failed (%v)", e.OriginalError, e.RollbackCause)
}

func (e *RollbackError) Unwrap() error {
	return e.OriginalError
}

func (e *RollbackError) Suggestion() string {
	return "Manual cleanup may be required. Check for orphaned directories, containers, or port reservations"
}

// Suggester interface for errors that can provide actionable suggestions
type Suggester interface {
	Suggestion() string
}

// GetSuggestion returns a suggestion for the error if available
func GetSuggestion(err error) string {
	var suggester Suggester
	if errors.As(err, &suggester) {
		return suggester.Suggestion()
	}
	return ""
}

// NewPortInUseError creates a new PortInUseError
func NewPortInUseError(port int, service string) *PortInUseError {
	return &PortInUseError{Port: port, Service: service}
}

// NewValidationError creates a new ValidationError
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

// NewGitError creates a new GitError
func NewGitError(operation string, cause error) *GitError {
	return &GitError{Operation: operation, Cause: cause}
}

// NewDockerError creates a new DockerError
func NewDockerError(operation string, cause error) *DockerError {
	return &DockerError{Operation: operation, Cause: cause}
}

// NewSetupError creates a new SetupError
func NewSetupError(step string, cause error) *SetupError {
	return &SetupError{Step: step, Cause: cause}
}

// NewRollbackError creates a new RollbackError
func NewRollbackError(original, rollbackCause error) *RollbackError {
	return &RollbackError{OriginalError: original, RollbackCause: rollbackCause}
}
