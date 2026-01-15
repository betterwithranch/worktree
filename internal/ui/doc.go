// Package ui provides terminal output formatting and user interaction utilities.
//
// The package handles all user-facing output including:
//   - Formatted text output (headers, success/warning/error messages)
//   - Table rendering
//   - JSON output
//   - Interactive prompts
//   - Progress indicators
//
// Writer
//
// The Writer type handles formatted output with support for:
//   - Color-coded messages (success=green, warning=yellow, error=red)
//   - Quiet mode (suppresses non-essential output)
//   - JSON mode (outputs structured data instead of formatted text)
//   - No-color mode (for CI/CD environments)
//
// Example:
//
//	writer := ui.NewWriter(noColor, jsonOutput, quiet)
//	writer.Success("Worktree created at %s", path)
//	writer.Warning("Docker cleanup failed: %v", err)
//
// Prompter
//
// The Prompter type handles interactive user input:
//   - Branch selection (with new branch creation option)
//   - Worktree ID selection (with used ID display)
//   - Directory path input (with default suggestion)
//   - Yes/No confirmation prompts
//   - Selection from a list of options
//
// Tables
//
// The package provides simple table rendering for list output:
//
//	table := writer.NewTable("Name", "Branch", "Status")
//	table.AddRow("myapp-1", "feature/x", "configured")
//	table.Render()
//
// Progress
//
// Step progress indicators show command execution status:
//
//	progress := ui.NewStepProgress(commands)
//	progress.StartStep(0)
//	progress.CompleteStep() // or progress.FailStep(err)
package ui
