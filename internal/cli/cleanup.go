package cli

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/docker"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	cleanupDryRun bool
	cleanupYes    bool
	cleanupAll    bool
)

var cleanupCmd = &cobra.Command{
	Use:   "cleanup",
	Short: "Clean orphaned Docker resources from deleted worktrees",
	Long: `Clean up Docker resources that were left behind from deleted worktrees.

This command finds Docker containers, networks, and volumes that match the
worktree naming pattern but don't have a corresponding active worktree.

By default, it shows orphaned resources grouped by worktree ID and prompts
for confirmation before cleaning.

Examples:
  # Interactive cleanup
  worktree cleanup

  # Preview what would be cleaned
  worktree cleanup --dry-run

  # Clean all orphaned resources without prompting
  worktree cleanup --all --yes`,
	RunE: runCleanup,
}

func init() {
	cleanupCmd.Flags().BoolVar(&cleanupDryRun, "dry-run", false, "Show what would be cleaned without making changes")
	cleanupCmd.Flags().BoolVarP(&cleanupYes, "yes", "y", false, "Skip confirmation prompts")
	cleanupCmd.Flags().BoolVar(&cleanupAll, "all", false, "Clean all orphaned resources (not just selected IDs)")
	rootCmd.AddCommand(cleanupCmd)
}

// orphanedResources groups Docker resources by worktree ID
type orphanedResources struct {
	WorktreeID int
	Containers []docker.Container
	Networks   []docker.Network
	Volumes    []docker.Volume
}

func (o *orphanedResources) TotalCount() int {
	return len(o.Containers) + len(o.Networks) + len(o.Volumes)
}

func runCleanup(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Try to load config (required for cleanup)
	cfg, err := config.Load(GetConfigFile())
	if err != nil {
		return fmt.Errorf("failed to load config: %w (cleanup requires .worktree.yaml)", err)
	}

	// Check Docker availability
	dockerClient := docker.NewClient()
	if !dockerClient.IsAvailable(ctx) {
		return fmt.Errorf("Docker is not available")
	}

	// Get active worktree IDs
	gitMgr := git.NewWorktreeManager("")
	activeIDs, err := getActiveWorktreeIDs(ctx, gitMgr, cfg)
	if err != nil {
		Logger.Warn("failed to get active worktree IDs", "error", err)
	}
	Logger.Debug("active worktree IDs", "ids", activeIDs)

	// Find orphaned resources
	orphans, err := findOrphanedResources(ctx, dockerClient, cfg, activeIDs)
	if err != nil {
		return fmt.Errorf("failed to find orphaned resources: %w", err)
	}

	if len(orphans) == 0 {
		writer.Success("No orphaned Docker resources found")
		return nil
	}

	// Show what was found
	writer.Header("Orphaned Docker Resources")
	writer.Println("")

	for _, o := range orphans {
		writer.Println("Worktree ID %d:", o.WorktreeID)
		if len(o.Containers) > 0 {
			writer.Println("  Containers: %d", len(o.Containers))
			for _, c := range o.Containers {
				writer.Dim("    - %s (%s)", c.Name, c.State)
			}
		}
		if len(o.Networks) > 0 {
			writer.Println("  Networks: %d", len(o.Networks))
			for _, n := range o.Networks {
				writer.Dim("    - %s", n.Name)
			}
		}
		if len(o.Volumes) > 0 {
			writer.Println("  Volumes: %d", len(o.Volumes))
			for _, v := range o.Volumes {
				writer.Dim("    - %s", v.Name)
			}
		}
		writer.Println("")
	}

	// Dry run mode
	if cleanupDryRun {
		totalResources := 0
		for _, o := range orphans {
			totalResources += o.TotalCount()
		}
		writer.Info("Would clean %d resources from %d orphaned worktree IDs", totalResources, len(orphans))
		return nil
	}

	// Select what to clean
	var toClean []orphanedResources
	if cleanupAll {
		toClean = orphans
	} else if !cleanupYes {
		// Interactive selection
		options := make([]string, len(orphans))
		for i, o := range orphans {
			options[i] = fmt.Sprintf("ID %d (%d resources)", o.WorktreeID, o.TotalCount())
		}

		selected, err := prompter.PromptMultiSelect(
			"Select worktree IDs to clean",
			"Choose which orphaned worktrees to clean up",
			options,
		)
		if err != nil {
			return err
		}

		if len(selected) == 0 {
			writer.Info("No resources selected for cleanup")
			return nil
		}

		// Map selections back to orphans
		selectedSet := make(map[string]bool)
		for _, s := range selected {
			selectedSet[s] = true
		}

		for i, o := range orphans {
			if selectedSet[options[i]] {
				toClean = append(toClean, o)
			}
		}
	} else {
		return fmt.Errorf("--all or interactive mode required to select resources to clean")
	}

	// Confirm cleanup
	if !cleanupYes && !quiet {
		totalResources := 0
		for _, o := range toClean {
			totalResources += o.TotalCount()
		}

		confirmed, err := prompter.PromptConfirm(
			"Clean up resources?",
			fmt.Sprintf("This will remove %d Docker resources from %d worktree IDs", totalResources, len(toClean)),
			false,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			writer.Info("Cleanup cancelled")
			return nil
		}
	}

	// Execute cleanup
	return executeCleanup(ctx, writer, dockerClient, toClean)
}

func getActiveWorktreeIDs(ctx context.Context, gitMgr *git.GitWorktreeManager, cfg *config.Config) (map[int]bool, error) {
	worktrees, err := gitMgr.List(ctx)
	if err != nil {
		return nil, err
	}

	activeIDs := make(map[int]bool)
	// Main worktree is ID 0
	activeIDs[0] = true

	for _, wt := range worktrees {
		info := buildWorktreeInfo(wt, cfg)
		if info.WorktreeID > 0 {
			activeIDs[info.WorktreeID] = true
		}
	}

	return activeIDs, nil
}

func findOrphanedResources(ctx context.Context, client *docker.DockerClient, cfg *config.Config, activeIDs map[int]bool) ([]orphanedResources, error) {
	// Build pattern to find resources belonging to this project
	// Pattern should match project name followed by worktree ID
	projectPattern := regexp.MustCompile(fmt.Sprintf(`(?i)%s[-_]?(\d+)[-_]?`, regexp.QuoteMeta(cfg.ProjectName)))

	// Find all containers
	containers, err := client.ListContainers(ctx, docker.ContainerFilter{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}

	// Find all networks
	networks, err := client.ListNetworks(ctx, docker.NetworkFilter{})
	if err != nil {
		return nil, fmt.Errorf("failed to list networks: %w", err)
	}

	// Find all volumes
	volumes, err := client.ListVolumes(ctx, docker.VolumeFilter{})
	if err != nil {
		return nil, fmt.Errorf("failed to list volumes: %w", err)
	}

	// Group by worktree ID
	orphanMap := make(map[int]*orphanedResources)

	// Process containers
	for _, c := range containers {
		matches := projectPattern.FindStringSubmatch(c.Name)
		if len(matches) < 2 {
			continue
		}

		id, err := strconv.Atoi(matches[1])
		if err != nil {
			continue
		}

		// Skip if this ID has an active worktree
		if activeIDs[id] {
			continue
		}

		// Skip ID 0 (usually main/default resources)
		if id == 0 {
			continue
		}

		if orphanMap[id] == nil {
			orphanMap[id] = &orphanedResources{WorktreeID: id}
		}
		orphanMap[id].Containers = append(orphanMap[id].Containers, c)
	}

	// Process networks (skip default networks)
	for _, n := range networks {
		if n.Name == "bridge" || n.Name == "host" || n.Name == "none" {
			continue
		}

		matches := projectPattern.FindStringSubmatch(n.Name)
		if len(matches) < 2 {
			continue
		}

		id, err := strconv.Atoi(matches[1])
		if err != nil {
			continue
		}

		if activeIDs[id] {
			continue
		}

		if id == 0 {
			continue
		}

		if orphanMap[id] == nil {
			orphanMap[id] = &orphanedResources{WorktreeID: id}
		}
		orphanMap[id].Networks = append(orphanMap[id].Networks, n)
	}

	// Process volumes
	for _, v := range volumes {
		matches := projectPattern.FindStringSubmatch(v.Name)
		if len(matches) < 2 {
			continue
		}

		id, err := strconv.Atoi(matches[1])
		if err != nil {
			continue
		}

		if activeIDs[id] {
			continue
		}

		if id == 0 {
			continue
		}

		if orphanMap[id] == nil {
			orphanMap[id] = &orphanedResources{WorktreeID: id}
		}
		orphanMap[id].Volumes = append(orphanMap[id].Volumes, v)
	}

	// Convert map to sorted slice
	var result []orphanedResources
	for _, o := range orphanMap {
		result = append(result, *o)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].WorktreeID < result[j].WorktreeID
	})

	return result, nil
}

func executeCleanup(ctx context.Context, writer *ui.Writer, client *docker.DockerClient, orphans []orphanedResources) error {
	totalCleaned := 0
	errors := 0

	for _, o := range orphans {
		writer.Info("Cleaning up worktree ID %d...", o.WorktreeID)

		// Stop and remove containers first
		for _, c := range o.Containers {
			Logger.Debug("removing container", "name", c.Name)
			if err := client.StopAndRemoveContainer(ctx, c.ID); err != nil {
				writer.Warning("Failed to remove container %s: %v", c.Name, err)
				errors++
			} else {
				totalCleaned++
			}
		}

		// Remove networks
		for _, n := range o.Networks {
			Logger.Debug("removing network", "name", n.Name)
			if err := client.RemoveNetwork(ctx, n.ID); err != nil {
				writer.Warning("Failed to remove network %s: %v", n.Name, err)
				errors++
			} else {
				totalCleaned++
			}
		}

		// Remove volumes
		for _, v := range o.Volumes {
			Logger.Debug("removing volume", "name", v.Name)
			if err := client.RemoveVolume(ctx, v.Name, true); err != nil {
				writer.Warning("Failed to remove volume %s: %v", v.Name, err)
				errors++
			} else {
				totalCleaned++
			}
		}
	}

	writer.Println("")
	if errors > 0 {
		writer.Warning("Cleaned %d resources with %d errors", totalCleaned, errors)
	} else {
		writer.Success("Cleaned %d resources successfully", totalCleaned)
	}

	return nil
}
