package rollback

import (
	"context"
	"log/slog"
	"sync"

	werrors "github.com/craigisrael/worktree-cli/internal/errors"
)

// Action represents a rollback action that can be executed
type Action interface {
	// Name returns a descriptive name for this action
	Name() string
	// Execute performs the rollback action
	Execute(ctx context.Context) error
}

// Stack manages a collection of rollback actions
type Stack struct {
	mu      sync.Mutex
	actions []Action
	logger  *slog.Logger
}

// NewStack creates a new rollback stack
func NewStack(logger *slog.Logger) *Stack {
	if logger == nil {
		logger = slog.Default()
	}
	return &Stack{
		actions: make([]Action, 0),
		logger:  logger,
	}
}

// Push adds a rollback action to the stack
func (s *Stack) Push(action Action) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = append(s.actions, action)
	s.logger.Debug("rollback action registered", "action", action.Name())
}

// Clear removes all actions from the stack (call on success)
func (s *Stack) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = nil
	s.logger.Debug("rollback stack cleared")
}

// Execute performs all rollback actions in reverse order (LIFO)
// Returns an error if any rollback action fails
func (s *Stack) Execute(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.actions) == 0 {
		return nil
	}

	s.logger.Info("executing rollback", "action_count", len(s.actions))

	var rollbackErrors []error
	// Execute in reverse order
	for i := len(s.actions) - 1; i >= 0; i-- {
		action := s.actions[i]
		s.logger.Debug("executing rollback action", "action", action.Name())

		if err := action.Execute(ctx); err != nil {
			s.logger.Error("rollback action failed", "action", action.Name(), "error", err)
			rollbackErrors = append(rollbackErrors, err)
			// Continue with other rollback actions even if one fails
		} else {
			s.logger.Debug("rollback action completed", "action", action.Name())
		}
	}

	s.actions = nil

	if len(rollbackErrors) > 0 {
		// Return the first error (most recent in reverse order)
		return rollbackErrors[0]
	}

	s.logger.Info("rollback completed successfully")
	return nil
}

// ExecuteWithOriginal performs rollback and wraps errors appropriately
func (s *Stack) ExecuteWithOriginal(ctx context.Context, originalErr error) error {
	rollbackErr := s.Execute(ctx)
	if rollbackErr != nil {
		return werrors.NewRollbackError(originalErr, rollbackErr)
	}
	return originalErr
}

// FuncAction is a simple function-based rollback action
type FuncAction struct {
	name string
	fn   func(ctx context.Context) error
}

// NewFuncAction creates a new function-based rollback action
func NewFuncAction(name string, fn func(ctx context.Context) error) *FuncAction {
	return &FuncAction{name: name, fn: fn}
}

func (a *FuncAction) Name() string {
	return a.name
}

func (a *FuncAction) Execute(ctx context.Context) error {
	return a.fn(ctx)
}

// RemoveDirectoryAction is a rollback action to remove a directory
type RemoveDirectoryAction struct {
	Path string
}

func (a *RemoveDirectoryAction) Name() string {
	return "remove directory: " + a.Path
}

func (a *RemoveDirectoryAction) Execute(ctx context.Context) error {
	// Implementation will be added when os operations are implemented
	// For now, return nil as a placeholder
	return nil
}

// ReleasePortAction is a rollback action to release a port reservation
type ReleasePortAction struct {
	WorktreeID  int
	ProjectName string
}

func (a *ReleasePortAction) Name() string {
	return "release port reservation"
}

func (a *ReleasePortAction) Execute(ctx context.Context) error {
	// Implementation will be added when port management is implemented
	return nil
}

// RemoveWorktreeAction is a rollback action to remove a git worktree
type RemoveWorktreeAction struct {
	Path string
}

func (a *RemoveWorktreeAction) Name() string {
	return "remove worktree: " + a.Path
}

func (a *RemoveWorktreeAction) Execute(ctx context.Context) error {
	// Implementation will be added when git operations are implemented
	return nil
}
