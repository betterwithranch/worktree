package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/craigisrael/worktree-cli/internal/ports"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	reservationsPruneDryRun bool
	reservationsPruneYes    bool
)

var reservationsCmd = &cobra.Command{
	Use:   "reservations",
	Short: "Manage port reservations",
	Long: `Manage port reservations for worktrees.

Port reservations track which worktree IDs are in use across all projects,
preventing port conflicts between different worktrees.

Subcommands:
  list   - Show all current port reservations
  prune  - Remove stale reservations (missing directories)`,
}

var reservationsListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show all port reservations",
	Long: `Display all current port reservations.

This shows which worktree IDs are reserved for each project, along with
the directory path and when the reservation was created/last verified.

Examples:
  worktree reservations list
  worktree reservations list --json`,
	RunE: runReservationsList,
}

var reservationsPruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove stale reservations",
	Long: `Remove port reservations for worktrees that no longer exist.

A reservation is considered stale if its directory path no longer exists
on the filesystem. This can happen when:
  - A worktree was manually deleted
  - The directory was moved or renamed
  - The filesystem was cleaned up

Examples:
  worktree reservations prune
  worktree reservations prune --dry-run
  worktree reservations prune --yes`,
	RunE: runReservationsPrune,
}

func init() {
	reservationsPruneCmd.Flags().BoolVar(&reservationsPruneDryRun, "dry-run", false, "Show what would be pruned without making changes")
	reservationsPruneCmd.Flags().BoolVarP(&reservationsPruneYes, "yes", "y", false, "Skip confirmation prompts")

	reservationsCmd.AddCommand(reservationsListCmd)
	reservationsCmd.AddCommand(reservationsPruneCmd)
	rootCmd.AddCommand(reservationsCmd)
}

func runReservationsList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

	// Get reservation store
	store, err := ports.NewReservationStore()
	if err != nil {
		return fmt.Errorf("failed to access reservation store: %w", err)
	}

	// Load reservations
	reservations, err := store.Load(ctx)
	if err != nil {
		return fmt.Errorf("failed to load reservations: %w", err)
	}

	if len(reservations) == 0 {
		writer.Info("No port reservations found")
		writer.Dim("Reservations file: %s", store.Path())
		return nil
	}

	// JSON output
	if jsonOutput {
		return writer.JSON(reservations)
	}

	// Table output
	writer.Header("Port Reservations")
	writer.Println("")

	table := writer.NewTable("ID", "Project", "Path", "Created", "Last Verified", "Status")

	for _, r := range reservations {
		// Check if directory exists
		status := "active"
		if _, err := os.Stat(r.ProjectPath); os.IsNotExist(err) {
			status = "stale"
		}

		// Format timestamps
		created := formatRelativeTime(r.CreatedAt)
		lastVerified := formatRelativeTime(r.LastVerified)

		table.AddRow(
			strconv.Itoa(r.WorktreeID),
			r.ProjectName,
			truncatePath(r.ProjectPath, 40),
			created,
			lastVerified,
			writer.StatusIndicator(status),
		)
	}

	table.Render()

	writer.Println("")
	writer.Dim("Reservations file: %s", store.Path())
	writer.Println("Total: %d reservations", len(reservations))

	return nil
}

func runReservationsPrune(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Get reservation store
	store, err := ports.NewReservationStore()
	if err != nil {
		return fmt.Errorf("failed to access reservation store: %w", err)
	}

	// Load reservations
	reservations, err := store.Load(ctx)
	if err != nil {
		return fmt.Errorf("failed to load reservations: %w", err)
	}

	// Find stale reservations
	var stale []ports.Reservation
	var active []ports.Reservation

	for _, r := range reservations {
		if _, err := os.Stat(r.ProjectPath); os.IsNotExist(err) {
			stale = append(stale, r)
		} else {
			active = append(active, r)
		}
	}

	if len(stale) == 0 {
		writer.Success("No stale reservations found")
		return nil
	}

	// Show stale reservations
	writer.Header("Stale Reservations")
	writer.Println("")

	for _, r := range stale {
		writer.Println("  ID %d: %s", r.WorktreeID, r.ProjectName)
		writer.Dim("         Path: %s", r.ProjectPath)
		writer.Dim("         Created: %s", formatRelativeTime(r.CreatedAt))
	}
	writer.Println("")

	// Dry run mode
	if reservationsPruneDryRun {
		writer.Info("Would prune %d stale reservations", len(stale))
		return nil
	}

	// Confirm pruning
	if !reservationsPruneYes && !quiet {
		confirmed, err := prompter.PromptConfirm(
			"Prune stale reservations?",
			fmt.Sprintf("This will remove %d stale reservations", len(stale)),
			false,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			writer.Info("Prune cancelled")
			return nil
		}
	}

	// Save only active reservations
	if err := store.Save(ctx, active); err != nil {
		return fmt.Errorf("failed to save reservations: %w", err)
	}

	writer.Success("Pruned %d stale reservations", len(stale))
	return nil
}

// formatRelativeTime formats a time as a relative string (e.g., "2 days ago")
func formatRelativeTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}

	duration := time.Since(t)

	switch {
	case duration < time.Minute:
		return "just now"
	case duration < time.Hour:
		minutes := int(duration.Minutes())
		if minutes == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", minutes)
	case duration < 24*time.Hour:
		hours := int(duration.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	case duration < 30*24*time.Hour:
		days := int(duration.Hours() / 24)
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	default:
		return t.Format("Jan 2, 2006")
	}
}

// truncatePath truncates a path to fit within maxLen characters
func truncatePath(path string, maxLen int) string {
	if len(path) <= maxLen {
		return path
	}

	// Try to keep the end of the path (most informative)
	if maxLen <= 3 {
		return "..."
	}

	return "..." + path[len(path)-maxLen+3:]
}
