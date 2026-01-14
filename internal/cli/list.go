package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/env"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	listOutputFormat string
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all worktrees with port assignments",
	Long: `List all git worktrees in the repository with their branch names,
port assignments, and configuration status.

Output formats:
  table  - Formatted table (default)
  json   - JSON array of worktree objects
  wide   - Table with additional columns
  name   - Just worktree names (for scripting)`,
	RunE: runList,
}

func init() {
	listCmd.Flags().StringVarP(&listOutputFormat, "output", "o", "table", "Output format: table, json, wide, name")
	rootCmd.AddCommand(listCmd)
}

// WorktreeInfo contains information about a worktree for display
type WorktreeInfo struct {
	Name       string            `json:"name"`
	Path       string            `json:"path"`
	Branch     string            `json:"branch"`
	WorktreeID int               `json:"worktree_id,omitempty"`
	IsMain     bool              `json:"is_main"`
	Status     string            `json:"status"`
	Ports      map[string]int    `json:"ports,omitempty"`
	EnvVars    map[string]string `json:"env_vars,omitempty"`
}

func runList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput || listOutputFormat == "json", quiet)

	// Get git worktrees
	gitMgr := git.NewWorktreeManager("")
	if !gitMgr.IsGitRepo(ctx) {
		return fmt.Errorf("not a git repository")
	}

	worktrees, err := gitMgr.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list worktrees: %w", err)
	}

	// Try to load config (optional - we can list worktrees without it)
	var cfg *config.Config
	cfgPath := GetConfigFile()
	cfg, _ = config.Load(cfgPath) // Ignore error - config may not exist

	// Build worktree info list
	infos := make([]WorktreeInfo, 0, len(worktrees))
	for _, wt := range worktrees {
		info := buildWorktreeInfo(wt, cfg)
		infos = append(infos, info)
	}

	// Output based on format
	switch listOutputFormat {
	case "json":
		return writer.JSON(infos)
	case "name":
		for _, info := range infos {
			fmt.Println(info.Name)
		}
		return nil
	case "wide":
		return renderWideTable(writer, infos, cfg)
	default:
		return renderTable(writer, infos, cfg)
	}
}

func buildWorktreeInfo(wt git.Worktree, cfg *config.Config) WorktreeInfo {
	info := WorktreeInfo{
		Path:   wt.Path,
		Branch: wt.Branch,
		IsMain: wt.IsMain,
		Ports:  make(map[string]int),
	}

	// Determine name from path
	info.Name = filepath.Base(wt.Path)

	// Determine status
	if wt.IsMain {
		info.Status = "main"
	} else {
		info.Status = "unconfigured"
	}

	// Try to read env file to get worktree ID and ports
	if cfg != nil {
		envPath := filepath.Join(wt.Path, cfg.EnvFiles.WriteTo)
		envFile, err := env.Load(envPath)
		if err == nil {
			// Get worktree ID
			if idStr, ok := envFile.Get(cfg.GetWorktreeIDVar()); ok {
				if id, err := strconv.Atoi(idStr); err == nil {
					info.WorktreeID = id
					info.Status = "configured"

					// Get port values from env file
					for _, svc := range cfg.Services {
						if portStr, ok := envFile.Get(svc.EnvVar); ok {
							if port, err := strconv.Atoi(portStr); err == nil {
								info.Ports[svc.Name] = port
							}
						}
					}
				}
			}
		}

		// For main worktree, use base ports
		if wt.IsMain {
			for _, svc := range cfg.Services {
				info.Ports[svc.Name] = svc.BasePort
			}
		}
	}

	// Check if worktree directory still exists
	if _, err := os.Stat(wt.Path); os.IsNotExist(err) {
		info.Status = "stale"
	}

	return info
}

func renderTable(writer *ui.Writer, infos []WorktreeInfo, cfg *config.Config) error {
	// Determine which service columns to show
	var serviceNames []string
	if cfg != nil {
		for _, svc := range cfg.Services {
			serviceNames = append(serviceNames, svc.Name)
		}
	}

	// Build headers
	headers := []string{"Name", "Branch"}
	if len(serviceNames) > 0 {
		// Show first 3 services max in compact view
		maxServices := 3
		if len(serviceNames) < maxServices {
			maxServices = len(serviceNames)
		}
		for i := 0; i < maxServices; i++ {
			headers = append(headers, serviceNames[i])
		}
	}
	headers = append(headers, "Status")

	table := writer.NewTable(headers...)

	for _, info := range infos {
		row := []string{info.Name, info.Branch}

		// Add port values
		if len(serviceNames) > 0 {
			maxServices := 3
			if len(serviceNames) < maxServices {
				maxServices = len(serviceNames)
			}
			for i := 0; i < maxServices; i++ {
				svc := serviceNames[i]
				if port, ok := info.Ports[svc]; ok {
					row = append(row, strconv.Itoa(port))
				} else {
					row = append(row, "-")
				}
			}
		}

		row = append(row, writer.StatusIndicator(info.Status))
		table.AddRow(row...)
	}

	table.Render()
	return nil
}

func renderWideTable(writer *ui.Writer, infos []WorktreeInfo, cfg *config.Config) error {
	// Determine which service columns to show
	var serviceNames []string
	if cfg != nil {
		for _, svc := range cfg.Services {
			serviceNames = append(serviceNames, svc.Name)
		}
	}

	// Build headers
	headers := []string{"Name", "Branch", "ID", "Path"}
	for _, svc := range serviceNames {
		headers = append(headers, svc)
	}
	headers = append(headers, "Status")

	table := writer.NewTable(headers...)

	for _, info := range infos {
		idStr := "-"
		if info.WorktreeID > 0 {
			idStr = strconv.Itoa(info.WorktreeID)
		}

		row := []string{info.Name, info.Branch, idStr, info.Path}

		// Add port values
		for _, svc := range serviceNames {
			if port, ok := info.Ports[svc]; ok {
				row = append(row, strconv.Itoa(port))
			} else {
				row = append(row, "-")
			}
		}

		row = append(row, writer.StatusIndicator(info.Status))
		table.AddRow(row...)
	}

	table.Render()
	return nil
}
