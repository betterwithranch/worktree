package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/docker"
	"github.com/craigisrael/worktree-cli/internal/env"
	werrors "github.com/craigisrael/worktree-cli/internal/errors"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ports"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	deleteID       int
	deleteYes      bool
	deleteDryRun   bool
	deleteForce    bool
	deleteNoDocker bool
)

var deleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a worktree and clean up Docker resources",
	Long: `Delete a git worktree and its associated Docker resources.

This command must be run from the main worktree. It will:
  1. Run the pre_delete hook if configured
  2. Stop Docker containers associated with the worktree
  3. Remove Docker volumes and networks
  4. Remove the git worktree
  5. Release the port reservation

Interactive mode (default):
  Displays a list of worktrees to select for deletion.

Non-interactive mode (--yes):
  Requires --id flag to specify which worktree to delete.

Examples:
  # Interactive mode
  worktree delete

  # Delete by ID
  worktree delete --id 1 --yes

  # Preview what would happen
  worktree delete --id 1 --dry-run

  # Force delete (skip Docker cleanup)
  worktree delete --id 1 --yes --no-docker`,
	RunE: runDelete,
}

func init() {
	deleteCmd.Flags().IntVar(&deleteID, "id", 0, "Worktree ID to delete")
	deleteCmd.Flags().BoolVarP(&deleteYes, "yes", "y", false, "Skip confirmation prompts")
	deleteCmd.Flags().BoolVar(&deleteDryRun, "dry-run", false, "Show what would be done without making changes")
	deleteCmd.Flags().BoolVarP(&deleteForce, "force", "f", false, "Force delete even if worktree has changes")
	deleteCmd.Flags().BoolVar(&deleteNoDocker, "no-docker", false, "Skip Docker cleanup")
	rootCmd.AddCommand(deleteCmd)
}

type deleteTarget struct {
	worktree    git.Worktree
	worktreeID  int
	projectName string
	dockerName  string
	isStale     bool
}

func runDelete(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Get current working directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	// Check if we're in a git repo
	gitMgr := git.NewWorktreeManager("")
	if !gitMgr.IsGitRepo(ctx) {
		return fmt.Errorf("not a git repository")
	}

	// Check if this is the main worktree
	isMain, err := git.IsMainWorktree(ctx, cwd)
	if err != nil {
		return fmt.Errorf("failed to check worktree status: %w", err)
	}
	if !isMain {
		return fmt.Errorf("delete must be run from the main worktree")
	}

	// Try to load config (optional)
	cfg, _ := config.Load(GetConfigFile())

	// Get list of worktrees
	worktrees, err := gitMgr.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list worktrees: %w", err)
	}

	// Filter to non-main worktrees
	var targets []deleteTarget
	for _, wt := range worktrees {
		if wt.IsMain {
			continue
		}

		target := buildDeleteTarget(wt, cfg)
		targets = append(targets, target)
	}

	if len(targets) == 0 {
		writer.Info("No worktrees to delete")
		return nil
	}

	// Select target
	var selected *deleteTarget
	if deleteID != 0 {
		// Find by ID
		for i, t := range targets {
			if t.worktreeID == deleteID {
				selected = &targets[i]
				break
			}
		}
		if selected == nil {
			return fmt.Errorf("no worktree found with ID %d", deleteID)
		}
	} else if !deleteYes {
		// Interactive selection
		s, err := selectDeleteTarget(prompter, targets)
		if err != nil {
			return err
		}
		selected = s
	} else {
		return fmt.Errorf("--id is required in non-interactive mode")
	}

	// Dry run mode
	if deleteDryRun {
		return showDeleteDryRun(writer, cfg, selected)
	}

	// Confirm deletion
	if !deleteYes && !quiet {
		confirmed, err := confirmDelete(prompter, selected)
		if err != nil {
			return err
		}
		if !confirmed {
			writer.Info("Delete cancelled")
			return nil
		}
	}

	// Execute deletion
	return executeDelete(ctx, writer, cfg, cwd, selected)
}

func buildDeleteTarget(wt git.Worktree, cfg *config.Config) deleteTarget {
	target := deleteTarget{
		worktree: wt,
		isStale:  false,
	}

	// Check if directory exists
	if _, err := os.Stat(wt.Path); os.IsNotExist(err) {
		target.isStale = true
	}

	// Try to get worktree ID from env file
	if cfg != nil && !target.isStale {
		target.projectName = cfg.ProjectName

		envPath := filepath.Join(wt.Path, cfg.EnvFiles.WriteTo)
		envFile, err := env.Load(envPath)
		if err == nil {
			if idStr, ok := envFile.Get(cfg.GetWorktreeIDVar()); ok {
				if id, err := strconv.Atoi(idStr); err == nil {
					target.worktreeID = id
				}
			}
		}

		// Build docker compose project name
		if cfg.Docker.ComposeProjectNameVar != "" && !target.isStale {
			if dockerName, ok := envFile.Get(cfg.Docker.ComposeProjectNameVar); ok {
				target.dockerName = dockerName
			} else if target.worktreeID > 0 {
				// Build from pattern
				target.dockerName = expandDockerPattern(
					cfg.Docker.ContainerPrefix,
					cfg.ProjectName,
					target.worktreeID,
				)
			}
		}
	}

	return target
}

func expandDockerPattern(pattern, projectName string, worktreeID int) string {
	result := pattern
	result = strings.ReplaceAll(result, "{project_name}", projectName)
	result = strings.ReplaceAll(result, "{id}", strconv.Itoa(worktreeID))
	return result
}

func selectDeleteTarget(prompter *ui.Prompter, targets []deleteTarget) (*deleteTarget, error) {
	options := make([]string, len(targets))
	for i, t := range targets {
		status := ""
		if t.isStale {
			status = " [stale]"
		}
		if t.worktreeID > 0 {
			options[i] = fmt.Sprintf("%d. %s (%s) - ID: %d%s",
				i+1, filepath.Base(t.worktree.Path), t.worktree.Branch, t.worktreeID, status)
		} else {
			options[i] = fmt.Sprintf("%d. %s (%s)%s",
				i+1, filepath.Base(t.worktree.Path), t.worktree.Branch, status)
		}
	}

	selected, err := prompter.PromptSelect(
		"Select worktree to delete",
		"Choose a worktree to delete (this cannot be undone)",
		options,
	)
	if err != nil {
		return nil, err
	}

	// Parse selection
	for i, opt := range options {
		if opt == selected {
			return &targets[i], nil
		}
	}

	return nil, fmt.Errorf("invalid selection")
}

func confirmDelete(prompter *ui.Prompter, target *deleteTarget) (bool, error) {
	description := fmt.Sprintf(
		"This will delete worktree '%s' (branch: %s)",
		filepath.Base(target.worktree.Path),
		target.worktree.Branch,
	)
	if target.dockerName != "" {
		description += fmt.Sprintf("\nDocker resources with prefix '%s' will be removed", target.dockerName)
	}

	return prompter.PromptConfirm("Delete worktree?", description, false)
}

func showDeleteDryRun(writer *ui.Writer, cfg *config.Config, target *deleteTarget) error {
	writer.Header("Dry Run - Delete Worktree")
	writer.Println("")

	summary := ui.NewSummaryBox("Target Worktree")
	summary.AddItem("Name", filepath.Base(target.worktree.Path))
	summary.AddItem("Branch", target.worktree.Branch)
	summary.AddItem("Path", target.worktree.Path)
	if target.worktreeID > 0 {
		summary.AddItem("Worktree ID", strconv.Itoa(target.worktreeID))
	}
	if target.isStale {
		summary.AddItem("Status", "stale (directory missing)")
	}
	summary.Render()

	writer.Header("Actions")
	actionNum := 1

	// Pre-delete hook
	if cfg != nil && cfg.Hooks.PreDelete != "" {
		writer.Println("  %d. Run pre_delete hook: %s", actionNum, cfg.Hooks.PreDelete)
		actionNum++
	}

	// Docker cleanup
	if target.dockerName != "" && !deleteNoDocker {
		writer.Println("  %d. Stop Docker containers for project: %s", actionNum, target.dockerName)
		actionNum++
		writer.Println("  %d. Remove Docker volumes matching pattern", actionNum)
		actionNum++
		writer.Println("  %d. Remove Docker networks matching pattern", actionNum)
		actionNum++
	}

	// Git worktree removal
	if target.isStale {
		writer.Println("  %d. Prune stale worktree reference", actionNum)
	} else {
		writer.Println("  %d. Remove git worktree: %s", actionNum, target.worktree.Path)
	}
	actionNum++

	// Port reservation cleanup
	if target.worktreeID > 0 && target.projectName != "" {
		writer.Println("  %d. Release port reservation for ID %d", actionNum, target.worktreeID)
	}

	writer.Println("")
	return nil
}

func executeDelete(ctx context.Context, writer *ui.Writer, cfg *config.Config, mainPath string, target *deleteTarget) error {
	gitMgr := git.NewWorktreeManager("")

	// Step 1: Run pre_delete hook
	if cfg != nil && cfg.Hooks.PreDelete != "" && !target.isStale {
		writer.Info("Running pre_delete hook...")
		hookPath := filepath.Join(target.worktree.Path, cfg.Hooks.PreDelete)
		if err := runHook(ctx, target.worktree.Path, hookPath); err != nil {
			// Hook failure is a warning, not fatal
			writer.Warning("pre_delete hook failed: %v", err)
		} else {
			writer.Success("Completed pre_delete hook")
		}
	}

	// Step 2: Docker cleanup
	if target.dockerName != "" && !deleteNoDocker {
		writer.Info("Stopping Docker services...")
		dockerClient := docker.NewClient()

		if dockerClient.IsAvailable(ctx) {
			// Try compose down first
			if err := dockerClient.ComposeDown(ctx, target.dockerName, true); err != nil {
				Logger.Debug("compose down failed, trying manual cleanup", "error", err)

				// Manual cleanup - find containers by pattern
				pattern := buildContainerPattern(target.projectName, target.worktreeID)
				if err := cleanupDockerResources(ctx, dockerClient, pattern, writer); err != nil {
					writer.Warning("Docker cleanup had errors: %v", err)
				}
			} else {
				writer.Success("Stopped Docker services")
			}
		} else {
			writer.Warning("Docker is not available, skipping Docker cleanup")
		}
	}

	// Step 3: Remove git worktree
	if target.isStale {
		writer.Info("Pruning stale worktree reference...")
		if err := gitMgr.Prune(ctx); err != nil {
			return &werrors.GitError{Operation: "worktree prune", Cause: err}
		}
		writer.Success("Pruned stale worktree reference")
	} else {
		writer.Info("Removing git worktree...")
		if err := gitMgr.Remove(ctx, target.worktree.Path, deleteForce); err != nil {
			return &werrors.GitError{Operation: "worktree remove", Cause: err}
		}
		writer.Success("Removed git worktree")
	}

	// Step 4: Release port reservation
	if target.worktreeID > 0 && target.projectName != "" {
		writer.Info("Releasing port reservation...")
		store, err := ports.NewReservationStore()
		if err != nil {
			writer.Warning("Failed to access reservation store: %v", err)
		} else {
			if err := store.Release(ctx, target.projectName, target.worktreeID); err != nil {
				Logger.Debug("no reservation to release", "error", err)
			} else {
				writer.Success("Released port reservation")
			}
		}
	}

	// Show success
	writer.Println("")
	writer.Success("Worktree '%s' deleted successfully", filepath.Base(target.worktree.Path))

	return nil
}

func buildContainerPattern(projectName string, worktreeID int) string {
	// Build pattern like "projectname-1-" or "projectname-worktree-1"
	// Use QuoteMeta to escape regex metacharacters in project names
	return fmt.Sprintf("%s.*%d", regexp.QuoteMeta(projectName), worktreeID)
}

func cleanupDockerResources(ctx context.Context, client *docker.DockerClient, pattern string, writer *ui.Writer) error {
	// Find and remove containers
	containers, err := client.ListContainers(ctx, docker.ContainerFilter{
		NamePattern: pattern,
		All:         true,
	})
	if err != nil {
		return fmt.Errorf("failed to list containers: %w", err)
	}

	for _, c := range containers {
		Logger.Debug("removing container", "name", c.Name, "id", c.ID)
		if err := client.StopAndRemoveContainer(ctx, c.ID); err != nil {
			writer.Warning("Failed to remove container %s: %v", c.Name, err)
		}
	}

	// Find and remove networks
	networks, err := client.ListNetworks(ctx, docker.NetworkFilter{
		NamePattern: pattern,
	})
	if err != nil {
		return fmt.Errorf("failed to list networks: %w", err)
	}

	for _, n := range networks {
		// Don't remove default networks
		if n.Name == "bridge" || n.Name == "host" || n.Name == "none" {
			continue
		}
		Logger.Debug("removing network", "name", n.Name, "id", n.ID)
		if err := client.RemoveNetwork(ctx, n.ID); err != nil {
			writer.Warning("Failed to remove network %s: %v", n.Name, err)
		}
	}

	// Find and remove volumes
	volumes, err := client.ListVolumes(ctx, docker.VolumeFilter{
		NamePattern: pattern,
	})
	if err != nil {
		return fmt.Errorf("failed to list volumes: %w", err)
	}

	for _, v := range volumes {
		Logger.Debug("removing volume", "name", v.Name)
		if err := client.RemoveVolume(ctx, v.Name, true); err != nil {
			writer.Warning("Failed to remove volume %s: %v", v.Name, err)
		}
	}

	return nil
}
