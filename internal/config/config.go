package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the .worktree.yaml configuration file
type Config struct {
	Version     string      `yaml:"version"`
	Extends     string      `yaml:"extends,omitempty"`
	ProjectName string      `yaml:"project_name"`
	Services    []Service   `yaml:"services"`
	EnvFiles    EnvFiles    `yaml:"env_files"`
	Validation  *Validation `yaml:"validation,omitempty"`
	CopyFiles   []string    `yaml:"copy_files,omitempty"`
	SetupCmd    string      `yaml:"setup_command,omitempty"`
	SetupCmds   []string    `yaml:"setup_commands,omitempty"`
	Docker      Docker      `yaml:"docker"`
	Hooks       Hooks       `yaml:"hooks,omitempty"`
	Defaults    Defaults    `yaml:"defaults,omitempty"`
}

// Service defines a port mapping for a service
type Service struct {
	Name      string   `yaml:"name"`
	BasePort  int      `yaml:"base_port"`
	EnvVar    string   `yaml:"env_var"`
	Required  bool     `yaml:"required,omitempty"`
	PortCount int      `yaml:"port_count,omitempty"`
	DependsOn []string `yaml:"depends_on,omitempty"`
}

// EnvFiles configures environment file handling
type EnvFiles struct {
	ReadFrom      []string `yaml:"read_from"`
	WriteTo       string   `yaml:"write_to"`
	WorktreeIDVar string   `yaml:"worktree_id_var,omitempty"`
}

// Validation configures worktree support validation
type Validation struct {
	File     string `yaml:"file"`
	Contains string `yaml:"contains"`
}

// Docker configures Docker-related settings
type Docker struct {
	ComposeProjectNameVar string `yaml:"compose_project_name_var,omitempty"`
	ContainerPrefix       string `yaml:"container_prefix,omitempty"`
	NetworkPattern        string `yaml:"network_pattern,omitempty"`
	VolumePattern         string `yaml:"volume_pattern,omitempty"`
}

// Hooks configures lifecycle hooks
type Hooks struct {
	PostCreate string `yaml:"post_create,omitempty"`
	PreDelete  string `yaml:"pre_delete,omitempty"`
}

// Defaults configures default values
type Defaults struct {
	DirectoryPattern string `yaml:"directory_pattern,omitempty"`
	MaxWorktrees     int    `yaml:"max_worktrees,omitempty"`
}

// DefaultConfig returns a Config with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		Version: "1",
		EnvFiles: EnvFiles{
			ReadFrom:      []string{".env", ".env.local"},
			WriteTo:       ".env.local",
			WorktreeIDVar: "WORKTREE_ID",
		},
		Docker: Docker{
			ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
			ContainerPrefix:       "{project_name}-{id}-",
			NetworkPattern:        "{project_name}-worktree-{id}-network",
			VolumePattern:         ".*-{id}[-_]",
		},
		Defaults: Defaults{
			DirectoryPattern: "../{project_name}-{id}",
			MaxWorktrees:     100,
		},
	}
}

// ConfigFileName is the default config file name
const ConfigFileName = ".worktree.yaml"

// Load reads and parses the config file from the given path or discovers it
func Load(configPath string) (*Config, error) {
	var path string
	var err error

	if configPath != "" {
		path = configPath
	} else {
		path, err = Discover()
		if err != nil {
			return nil, err
		}
	}

	// First, do a quick parse to check if this config extends another
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Check for extends field
	var peek struct {
		Extends string `yaml:"extends"`
	}
	if err := yaml.Unmarshal(data, &peek); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	var config *Config

	// Handle config inheritance via extends
	if peek.Extends != "" {
		// Validate extends path to prevent path traversal attacks
		if err := validateExtendsPath(peek.Extends); err != nil {
			return nil, fmt.Errorf("invalid extends path: %w", err)
		}

		// Load base config with defaults
		baseConfigPath := filepath.Join(filepath.Dir(path), peek.Extends)
		baseConfig, err := loadFromPath(baseConfigPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load base config from %s: %w", peek.Extends, err)
		}

		// Load child config without defaults (so we can tell what was explicitly set)
		childConfig, err := loadFromPathWithDefaults(path, false)
		if err != nil {
			return nil, err
		}

		config = mergeConfigs(baseConfig, childConfig)
	} else {
		config, err = loadFromPath(path)
		if err != nil {
			return nil, err
		}
	}

	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return config, nil
}

// loadFromPath reads and parses a single config file without inheritance
func loadFromPath(path string) (*Config, error) {
	return loadFromPathWithDefaults(path, true)
}

// loadFromPathWithDefaults reads and parses a config file, optionally applying defaults
func loadFromPathWithDefaults(path string, applyDefaults bool) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config *Config
	if applyDefaults {
		config = DefaultConfig()
	} else {
		config = &Config{}
	}
	if err := yaml.Unmarshal(data, config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return config, nil
}

// mergeConfigs merges a base config with an override config
// Override values take precedence over base values
func mergeConfigs(base, override *Config) *Config {
	result := *base

	// Override simple fields if set
	if override.Version != "" {
		result.Version = override.Version
	}
	if override.ProjectName != "" {
		result.ProjectName = override.ProjectName
	}
	if len(override.Services) > 0 {
		result.Services = override.Services
	}
	if override.EnvFiles.WriteTo != "" {
		result.EnvFiles = override.EnvFiles
	}
	if override.Validation != nil {
		result.Validation = override.Validation
	}
	if len(override.CopyFiles) > 0 {
		result.CopyFiles = override.CopyFiles
	}
	if override.SetupCmd != "" {
		result.SetupCmd = override.SetupCmd
	}
	if len(override.SetupCmds) > 0 {
		result.SetupCmds = override.SetupCmds
	}
	if override.Docker.ComposeProjectNameVar != "" {
		result.Docker = override.Docker
	}
	if override.Hooks.PostCreate != "" || override.Hooks.PreDelete != "" {
		result.Hooks = override.Hooks
	}
	if override.Defaults.DirectoryPattern != "" || override.Defaults.MaxWorktrees != 0 {
		if override.Defaults.DirectoryPattern != "" {
			result.Defaults.DirectoryPattern = override.Defaults.DirectoryPattern
		}
		if override.Defaults.MaxWorktrees != 0 {
			result.Defaults.MaxWorktrees = override.Defaults.MaxWorktrees
		}
	}

	return &result
}

// Discover walks up the directory tree to find .worktree.yaml
func Discover() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get current directory: %w", err)
	}

	dir := cwd
	for {
		configPath := filepath.Join(dir, ConfigFileName)
		if _, err := os.Stat(configPath); err == nil {
			return configPath, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", fmt.Errorf("config file %s not found (searched from %s to root)", ConfigFileName, cwd)
}

// Validate checks that the config has all required fields
func (c *Config) Validate() error {
	if c.ProjectName == "" {
		return errors.New("project_name is required")
	}

	if len(c.Services) == 0 {
		return errors.New("at least one service is required")
	}

	maxWorktrees := c.GetMaxWorktrees()

	for i, svc := range c.Services {
		if svc.Name == "" {
			return fmt.Errorf("service[%d].name is required", i)
		}
		if svc.BasePort <= 0 || svc.BasePort > 65535 {
			return fmt.Errorf("service[%d].base_port must be between 1 and 65535", i)
		}
		if svc.EnvVar == "" {
			return fmt.Errorf("service[%d].env_var is required", i)
		}

		// Validate port overflow
		portCount := svc.PortCount
		if portCount <= 0 {
			portCount = 1
		}
		maxPort := svc.BasePort + (maxWorktrees * portCount)
		if maxPort > 65535 {
			return fmt.Errorf("service[%d] (%s): base_port %d with %d worktrees and port_count %d would exceed port 65535 (max: %d)",
				i, svc.Name, svc.BasePort, maxWorktrees, portCount, maxPort)
		}

		// Validate depends_on references exist
		for _, dep := range svc.DependsOn {
			found := false
			for _, s := range c.Services {
				if s.Name == dep {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("service[%d] (%s): depends_on references unknown service '%s'", i, svc.Name, dep)
			}
		}
	}

	if c.EnvFiles.WriteTo == "" {
		return errors.New("env_files.write_to is required")
	}

	if c.Defaults.MaxWorktrees <= 0 {
		c.Defaults.MaxWorktrees = 100
	}

	return nil
}

// GetWorktreeIDVar returns the environment variable name for worktree ID
func (c *Config) GetWorktreeIDVar() string {
	if c.EnvFiles.WorktreeIDVar != "" {
		return c.EnvFiles.WorktreeIDVar
	}
	return "WORKTREE_ID"
}

// GetMaxWorktrees returns the maximum number of worktrees
func (c *Config) GetMaxWorktrees() int {
	if c.Defaults.MaxWorktrees > 0 {
		return c.Defaults.MaxWorktrees
	}
	return 100
}

// GetDirectoryPattern returns the directory pattern for new worktrees
func (c *Config) GetDirectoryPattern() string {
	if c.Defaults.DirectoryPattern != "" {
		return c.Defaults.DirectoryPattern
	}
	return "../{project_name}-{id}"
}

// GetSetupCommands returns the setup commands as a slice
// Handles both setup_command (string) and setup_commands (array) formats
func (c *Config) GetSetupCommands() []string {
	if len(c.SetupCmds) > 0 {
		return c.SetupCmds
	}
	if c.SetupCmd != "" {
		return []string{c.SetupCmd}
	}
	return nil
}

// GetPortCount returns the number of ports a service reserves
func (s *Service) GetPortCount() int {
	if s.PortCount > 0 {
		return s.PortCount
	}
	return 1
}

// validateExtendsPath checks that an extends path is safe to load.
// Extends paths must be relative and cannot traverse too far outside the config directory.
func validateExtendsPath(extendsPath string) error {
	if extendsPath == "" {
		return nil
	}
	cleaned := filepath.Clean(extendsPath)
	if filepath.IsAbs(cleaned) {
		return fmt.Errorf("extends path must be relative: %s", extendsPath)
	}
	// Count parent directory traversals to prevent reading arbitrary files
	// Allow some traversal (e.g., "../base.yaml") but limit it
	if strings.Count(cleaned, "..") > 2 {
		return fmt.Errorf("extends path traverses too many parent directories: %s", extendsPath)
	}
	return nil
}
