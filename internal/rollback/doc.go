// Package rollback provides transaction-like rollback support for worktree operations.
//
// When creating a worktree involves multiple steps (git worktree add, file copy,
// env generation, setup commands), a failure partway through can leave the
// system in an inconsistent state. The rollback package enables automatic
// cleanup when operations fail.
//
// Usage
//
// Create a rollback stack, push cleanup actions as you perform operations,
// and execute the stack if any operation fails:
//
//	rb := rollback.NewStack(logger)
//
//	// Create worktree
//	if err := gitMgr.Add(ctx, path, branch); err != nil {
//	    return err
//	}
//	rb.Push(rollback.NewFuncAction("remove worktree", func(ctx context.Context) error {
//	    return gitMgr.Remove(ctx, path, true)
//	}))
//
//	// Copy files
//	if err := copyFiles(); err != nil {
//	    rb.Execute(ctx) // Removes worktree
//	    return err
//	}
//
//	// Success - clear the stack
//	rb.Clear()
//
// Stack Behavior
//
// Actions are executed in LIFO order (last pushed, first executed), which
// naturally handles dependencies - later operations that depend on earlier
// ones are cleaned up first.
//
// Error Handling
//
// Rollback actions log errors but continue executing remaining actions.
// This ensures best-effort cleanup even when some cleanup actions fail.
package rollback
