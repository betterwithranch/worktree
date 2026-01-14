package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/docker"
	"github.com/craigisrael/worktree-cli/internal/env"
	"github.com/craigisrael/worktree-cli/internal/git"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show status of the current worktree",
	Long: `Display detailed status information about the current worktree.

This shows:
  - Current worktree ID and branch
  - Port allocations and availability
  - Docker container status
  - Configuration validation results

Examples:
  worktree status
  worktree status --json`,
	RunE: runStatus,
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

// StatusInfo contains all status information for JSON output
type StatusInfo struct {
	Worktree   WorktreeStatus   `json:"worktree"`
	Ports      []PortStatus     `json:"ports"`
	Docker     DockerStatus     `json:"docker"`
	Validation ValidationStatus `json:"validation"`
	Config     ConfigStatus     `json:"config"`
}

type WorktreeStatus struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	WorktreeID int    `json:"worktree_id"`
	IsMain     bool   `json:"is_main"`
}

type PortStatus struct {
	Service   string `json:"service"`
	Port      int    `json:"port"`
	EnvVar    string `json:"env_var"`
	Available bool   `json:"available"`
	InUse     bool   `json:"in_use"`
}

type DockerStatus struct {
	Available       bool   `json:"available"`
	ContainersTotal int    `json:"containers_total"`
	ContainersUp    int    `json:"containers_up"`
	ProjectName     string `json:"project_name,omitempty"`
}

type ValidationStatus struct {
	Passed  bool   `json:"passed"`
	File    string `json:"file,omitempty"`
	Message string `json:"message,omitempty"`
}

type ConfigStatus struct {
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Valid   bool   `json:"valid"`
	Message string `json:"message,omitempty"`
}

func runStatus(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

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

	// Initialize status info
	status := StatusInfo{}

	// Get worktree information
	status.Worktree = getWorktreeStatus(ctx, gitMgr, cwd)

	// Try to load config
	cfg, cfgErr := config.Load(GetConfigFile())
	status.Config = getConfigStatus(cfg, cfgErr)

	// If config loaded, get more detailed status
	if cfg != nil {
		status.Worktree.WorktreeID = getWorktreeID(cwd, cfg)
		status.Ports = getPortStatus(ctx, cwd, cfg)
		status.Docker = getDockerStatus(ctx, cfg, status.Worktree.WorktreeID)
		status.Validation = getValidationStatus(cwd, cfg)
	}

	// JSON output
	if jsonOutput {
		return writer.JSON(status)
	}

	// Formatted output
	renderStatus(writer, status, cfg)
	return nil
}

func getWorktreeStatus(ctx context.Context, gitMgr *git.GitWorktreeManager, cwd string) WorktreeStatus {
	status := WorktreeStatus{
		Path: cwd,
		Name: filepath.Base(cwd),
	}

	// Get current branch
	branch, err := gitMgr.GetCurrentBranch(ctx)
	if err == nil {
		status.Branch = branch
	}

	// Check if main worktree
	isMain, err := git.IsMainWorktree(ctx, cwd)
	if err == nil {
		status.IsMain = isMain
	}

	return status
}

func getWorktreeID(cwd string, cfg *config.Config) int {
	envPath := filepath.Join(cwd, cfg.EnvFiles.WriteTo)
	envFile, err := env.Load(envPath)
	if err != nil {
		return 0
	}

	if idStr, ok := envFile.Get(cfg.GetWorktreeIDVar()); ok {
		if id, err := strconv.Atoi(idStr); err == nil {
			return id
		}
	}

	return 0
}

func getPortStatus(ctx context.Context, cwd string, cfg *config.Config) []PortStatus {
	var ports []PortStatus

	// Load env file to get port values
	envPath := filepath.Join(cwd, cfg.EnvFiles.WriteTo)
	envFile, _ := env.Load(envPath)

	for _, svc := range cfg.Services {
		ps := PortStatus{
			Service: svc.Name,
			EnvVar:  svc.EnvVar,
		}

		// Get port from env file
		if envFile != nil {
			if portStr, ok := envFile.Get(svc.EnvVar); ok {
				if port, err := strconv.Atoi(portStr); err == nil {
					ps.Port = port
				}
			}
		}

		// Check port availability
		if ps.Port > 0 {
			ps.Available = isPortAvailable(ps.Port)
			ps.InUse = !ps.Available
		}

		ports = append(ports, ps)
	}

	return ports
}

func isPortAvailable(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

func getDockerStatus(ctx context.Context, cfg *config.Config, worktreeID int) DockerStatus {
	status := DockerStatus{}

	dockerClient := docker.NewClient()
	status.Available = dockerClient.IsAvailable(ctx)

	if !status.Available {
		return status
	}

	// Build project name pattern
	if worktreeID > 0 {
		status.ProjectName = fmt.Sprintf("%s-%d", cfg.ProjectName, worktreeID)
	}

	// Find containers matching this worktree
	pattern := fmt.Sprintf("%s.*%d", cfg.ProjectName, worktreeID)
	containers, err := dockerClient.ListContainers(ctx, docker.ContainerFilter{
		NamePattern: pattern,
		All:         true,
	})
	if err != nil {
		Logger.Debug("failed to list containers", "error", err)
		return status
	}

	status.ContainersTotal = len(containers)
	for _, c := range containers {
		if c.State == "running" {
			status.ContainersUp++
		}
	}

	return status
}

func getValidationStatus(cwd string, cfg *config.Config) ValidationStatus {
	status := ValidationStatus{
		Passed: true,
	}

	if cfg.Validation == nil || cfg.Validation.File == "" {
		return status
	}

	status.File = cfg.Validation.File
	filePath := filepath.Join(cwd, cfg.Validation.File)

	// Check if file exists
	content, err := os.ReadFile(filePath)
	if err != nil {
		status.Passed = false
		status.Message = fmt.Sprintf("file not found: %s", cfg.Validation.File)
		return status
	}

	// Check if file contains required string
	if cfg.Validation.Contains != "" {
		if !strings.Contains(string(content), cfg.Validation.Contains) {
			status.Passed = false
			status.Message = fmt.Sprintf("file does not contain '%s'", cfg.Validation.Contains)
			return status
		}
	}

	status.Message = "passed"
	return status
}

func getConfigStatus(cfg *config.Config, err error) ConfigStatus {
	status := ConfigStatus{}

	if err != nil {
		status.Found = false
		status.Valid = false
		status.Message = err.Error()
		return status
	}

	status.Found = true
	status.Valid = true

	// Try to find config path
	if path, err := config.Discover(); err == nil {
		status.Path = path
	}

	return status
}

func renderStatus(writer *ui.Writer, status StatusInfo, cfg *config.Config) {
	// Worktree section
	summary := ui.NewSummaryBox("Worktree Status")
	summary.AddItem("Name", status.Worktree.Name)
	summary.AddItem("Branch", status.Worktree.Branch)

	if status.Worktree.IsMain {
		summary.AddItem("Type", "main")
	} else {
		summary.AddItem("Type", "linked")
		if status.Worktree.WorktreeID > 0 {
			summary.AddItem("Worktree ID", strconv.Itoa(status.Worktree.WorktreeID))
		}
	}

	summary.AddItem("Path", status.Worktree.Path)
	summary.Render()

	// Config status
	if !status.Config.Found {
		writer.Warning("Configuration: not found")
		writer.Dim("  Run 'worktree init' to create a configuration file")
		writer.Println("")
		return
	}

	if status.Config.Path != "" {
		writer.Dim("Config: %s", status.Config.Path)
		writer.Println("")
	}

	// Ports section
	if len(status.Ports) > 0 {
		writer.Header("Ports")
		for _, p := range status.Ports {
			statusIcon := writer.StatusIndicator("available")
			if p.InUse {
				statusIcon = writer.StatusIndicator("in-use")
			}
			if p.Port == 0 {
				statusIcon = writer.StatusIndicator("unconfigured")
			}

			if p.Port > 0 {
				writer.Println("  %-12s %5d  %s", p.Service, p.Port, statusIcon)
			} else {
				writer.Println("  %-12s     -  %s", p.Service, statusIcon)
			}
		}
		writer.Println("")
	}

	// Docker section
	if status.Docker.Available {
		writer.Header("Docker")
		if status.Docker.ContainersTotal > 0 {
			writer.Println("  Containers: %d/%d running", status.Docker.ContainersUp, status.Docker.ContainersTotal)
		} else {
			writer.Println("  Containers: none found")
		}
		if status.Docker.ProjectName != "" {
			writer.Dim("  Project: %s", status.Docker.ProjectName)
		}
		writer.Println("")
	} else {
		writer.Dim("Docker: not available")
		writer.Println("")
	}

	// Validation section
	if status.Validation.File != "" {
		writer.Header("Validation")
		if status.Validation.Passed {
			writer.Println("  %s %s", writer.StatusIndicator("passed"), status.Validation.File)
		} else {
			writer.Println("  %s %s", writer.StatusIndicator("failed"), status.Validation.Message)
		}
		writer.Println("")
	}
}
