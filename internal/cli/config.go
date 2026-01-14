package cli

import (
	"fmt"
	"os"
	"strconv"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage worktree configuration",
	Long: `Manage and inspect the worktree configuration file.

Subcommands:
  show     - Display the current configuration
  validate - Check configuration for errors
  path     - Show the configuration file location`,
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Display the current configuration",
	Long: `Display the current worktree configuration.

Shows the parsed configuration with all values including defaults.
Use --raw to show the original file contents.

Examples:
  worktree config show
  worktree config show --raw
  worktree config show --json`,
	RunE: runConfigShow,
}

var configValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate the configuration file",
	Long: `Check the configuration file for errors and warnings.

Validates:
  - Required fields are present
  - Port numbers are valid
  - Port overflow won't occur with max worktrees
  - Service dependencies are valid
  - File paths exist (for copy_files)

Examples:
  worktree config validate`,
	RunE: runConfigValidate,
}

var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Show configuration file location",
	Long: `Display the path to the configuration file.

Shows where the configuration file is located or would be located.
Useful for scripting and debugging.

Examples:
  worktree config path`,
	RunE: runConfigPath,
}

var (
	configShowRaw bool
)

func init() {
	configShowCmd.Flags().BoolVar(&configShowRaw, "raw", false, "Show raw file contents")

	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configValidateCmd)
	configCmd.AddCommand(configPathCmd)
	rootCmd.AddCommand(configCmd)
}

func runConfigShow(cmd *cobra.Command, args []string) error {
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

	// Find config file
	configPath, err := findConfigPath(GetConfigFile())
	if err != nil {
		return fmt.Errorf("configuration file not found: %w", err)
	}

	// Raw mode - just show file contents
	if configShowRaw {
		content, err := os.ReadFile(configPath)
		if err != nil {
			return fmt.Errorf("failed to read config file: %w", err)
		}
		fmt.Print(string(content))
		return nil
	}

	// Load and parse config
	cfg, err := config.Load(GetConfigFile())
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// JSON output
	if jsonOutput {
		return writer.JSON(cfg)
	}

	// Formatted output
	writer.Dim("Config file: %s", configPath)
	writer.Println("")

	// Project info
	summary := ui.NewSummaryBox("Project Configuration")
	summary.AddItem("Version", cfg.Version)
	summary.AddItem("Project Name", cfg.ProjectName)
	summary.AddItem("Max Worktrees", strconv.Itoa(cfg.GetMaxWorktrees()))
	summary.AddItem("Directory Pattern", cfg.GetDirectoryPattern())
	summary.Render()

	// Services
	if len(cfg.Services) > 0 {
		writer.Header("Services")
		table := writer.NewTable("Name", "Base Port", "Env Var", "Port Count")
		for _, svc := range cfg.Services {
			portCount := svc.PortCount
			if portCount == 0 {
				portCount = 1
			}
			table.AddRow(svc.Name, strconv.Itoa(svc.BasePort), svc.EnvVar, strconv.Itoa(portCount))
		}
		table.Render()
		writer.Println("")
	}

	// Environment files
	writer.Header("Environment Files")
	writer.Println("  Read from: %v", cfg.EnvFiles.ReadFrom)
	writer.Println("  Write to:  %s", cfg.EnvFiles.WriteTo)
	writer.Println("  ID var:    %s", cfg.GetWorktreeIDVar())
	writer.Println("")

	// Copy files
	if len(cfg.CopyFiles) > 0 {
		writer.Header("Copy Files")
		for _, f := range cfg.CopyFiles {
			writer.Println("  - %s", f)
		}
		writer.Println("")
	}

	// Setup commands
	setupCmds := cfg.GetSetupCommands()
	if len(setupCmds) > 0 {
		writer.Header("Setup Commands")
		for i, cmd := range setupCmds {
			writer.Println("  %d. %s", i+1, cmd)
		}
		writer.Println("")
	}

	// Validation
	if cfg.Validation != nil && cfg.Validation.File != "" {
		writer.Header("Validation")
		writer.Println("  File:     %s", cfg.Validation.File)
		writer.Println("  Contains: %s", cfg.Validation.Contains)
		writer.Println("")
	}

	// Docker
	if cfg.Docker.ComposeProjectNameVar != "" {
		writer.Header("Docker")
		writer.Println("  Project Name Var: %s", cfg.Docker.ComposeProjectNameVar)
		if cfg.Docker.ContainerPrefix != "" {
			writer.Println("  Container Prefix: %s", cfg.Docker.ContainerPrefix)
		}
		if cfg.Docker.NetworkPattern != "" {
			writer.Println("  Network Pattern:  %s", cfg.Docker.NetworkPattern)
		}
		if cfg.Docker.VolumePattern != "" {
			writer.Println("  Volume Pattern:   %s", cfg.Docker.VolumePattern)
		}
		writer.Println("")
	}

	// Hooks
	if cfg.Hooks.PostCreate != "" || cfg.Hooks.PreDelete != "" {
		writer.Header("Hooks")
		if cfg.Hooks.PostCreate != "" {
			writer.Println("  Post Create: %s", cfg.Hooks.PostCreate)
		}
		if cfg.Hooks.PreDelete != "" {
			writer.Println("  Pre Delete:  %s", cfg.Hooks.PreDelete)
		}
		writer.Println("")
	}

	return nil
}

func runConfigValidate(cmd *cobra.Command, args []string) error {
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

	// Find config file
	configPath, err := findConfigPath(GetConfigFile())
	if err != nil {
		writer.Error("Configuration file not found")
		writer.Dim("Run 'worktree init' to create a configuration file")
		return nil
	}

	writer.Dim("Validating: %s", configPath)
	writer.Println("")

	// Load config (this also validates)
	cfg, err := config.Load(GetConfigFile())
	if err != nil {
		writer.Error("Configuration is invalid")
		writer.Println("")
		writer.Println("  %s", err.Error())
		return nil
	}

	// Additional validation checks
	var warnings []string

	// Check for potential port conflicts
	for _, svc := range cfg.Services {
		maxPort := svc.BasePort + cfg.GetMaxWorktrees()
		if svc.PortCount > 1 {
			maxPort = svc.BasePort + (cfg.GetMaxWorktrees() * 1000 * svc.PortCount)
		}
		if maxPort > 65535 {
			warnings = append(warnings, fmt.Sprintf(
				"Service '%s' may exceed port 65535 with max worktrees (base: %d, max: %d)",
				svc.Name, svc.BasePort, maxPort,
			))
		}
	}

	// Check copy_files exist
	cwd, _ := os.Getwd()
	for _, f := range cfg.CopyFiles {
		path := f
		if cwd != "" {
			path = cwd + "/" + f
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf(
				"Copy file not found: %s", f,
			))
		}
	}

	// Check validation file exists
	if cfg.Validation != nil && cfg.Validation.File != "" {
		path := cfg.Validation.File
		if cwd != "" {
			path = cwd + "/" + cfg.Validation.File
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf(
				"Validation file not found: %s", cfg.Validation.File,
			))
		}
	}

	// Check hooks exist
	if cfg.Hooks.PostCreate != "" {
		path := cfg.Hooks.PostCreate
		if cwd != "" {
			path = cwd + "/" + cfg.Hooks.PostCreate
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf(
				"Post-create hook not found: %s", cfg.Hooks.PostCreate,
			))
		}
	}
	if cfg.Hooks.PreDelete != "" {
		path := cfg.Hooks.PreDelete
		if cwd != "" {
			path = cwd + "/" + cfg.Hooks.PreDelete
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf(
				"Pre-delete hook not found: %s", cfg.Hooks.PreDelete,
			))
		}
	}

	// Show results
	writer.Success("Configuration is valid")
	writer.Println("")

	// Summary
	writer.Println("  Project:  %s", cfg.ProjectName)
	writer.Println("  Services: %d", len(cfg.Services))
	writer.Println("  Commands: %d", len(cfg.GetSetupCommands()))

	// Show warnings
	if len(warnings) > 0 {
		writer.Println("")
		writer.Warning("Warnings:")
		for _, w := range warnings {
			writer.Println("  - %s", w)
		}
	}

	return nil
}

func runConfigPath(cmd *cobra.Command, args []string) error {
	writer := ui.NewWriter(noColor, jsonOutput, quiet)

	// Try to find existing config
	configPath, err := findConfigPath(GetConfigFile())
	if err != nil {
		// Show where it would be
		cwd, _ := os.Getwd()
		if cwd != "" {
			configPath = cwd + "/.worktree.yaml"
		} else {
			configPath = ".worktree.yaml"
		}
		writer.Dim("(not found)")
	}

	if jsonOutput {
		return writer.JSON(map[string]string{"path": configPath})
	}

	fmt.Println(configPath)
	return nil
}

// ConfigToYAML converts a config to YAML string (for debugging)
func ConfigToYAML(cfg *config.Config) (string, error) {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// findConfigPath returns the path to the config file
func findConfigPath(explicitPath string) (string, error) {
	if explicitPath != "" {
		if _, err := os.Stat(explicitPath); err == nil {
			return explicitPath, nil
		}
		return "", fmt.Errorf("config file not found: %s", explicitPath)
	}
	return config.Discover()
}
