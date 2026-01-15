package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Version != "1" {
		t.Errorf("expected version '1', got '%s'", cfg.Version)
	}

	if cfg.Defaults.MaxWorktrees != 100 {
		t.Errorf("expected max_worktrees 100, got %d", cfg.Defaults.MaxWorktrees)
	}

	if cfg.EnvFiles.WorktreeIDVar != "WORKTREE_ID" {
		t.Errorf("expected worktree_id_var 'WORKTREE_ID', got '%s'", cfg.EnvFiles.WorktreeIDVar)
	}

	if cfg.Docker.ComposeProjectNameVar != "COMPOSE_PROJECT_NAME" {
		t.Errorf("expected compose_project_name_var 'COMPOSE_PROJECT_NAME', got '%s'", cfg.Docker.ComposeProjectNameVar)
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: false,
		},
		{
			name: "missing project_name",
			config: &Config{
				Services: []Service{
					{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "project_name is required",
		},
		{
			name: "no services",
			config: &Config{
				ProjectName: "myapp",
				Services:    []Service{},
				EnvFiles:    EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "at least one service is required",
		},
		{
			name: "service missing name",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{BasePort: 5432, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "service[0].name is required",
		},
		{
			name: "service invalid port",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 0, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "service[0].base_port must be between 1 and 65535",
		},
		{
			name: "service port too high",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 70000, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "service[0].base_port must be between 1 and 65535",
		},
		{
			name: "service missing env_var",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 5432},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "service[0].env_var is required",
		},
		{
			name: "missing write_to",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
				},
				EnvFiles: EnvFiles{},
			},
			wantErr: true,
			errMsg:  "env_files.write_to is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing '%s', got nil", tt.errMsg)
				} else if err.Error() != tt.errMsg {
					t.Errorf("expected error '%s', got '%s'", tt.errMsg, err.Error())
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Write a valid config file
	configContent := `
version: "1"
project_name: testapp
services:
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
  - name: redis
    base_port: 6379
    env_var: REDIS_PORT
env_files:
  read_from:
    - .env
    - .env.local
  write_to: .env.local
  worktree_id_var: WORKTREE_ID
validation:
  file: docker-compose.yml
  contains: WORKTREE_ID
copy_files:
  - config/master.key
  - certs/
setup_command: |
  bundle install
  bin/rails db:setup
docker:
  compose_project_name_var: COMPOSE_PROJECT_NAME
  container_prefix: "{project_name}-{id}-"
defaults:
  directory_pattern: "../{project_name}-{id}"
  max_worktrees: 50
`
	configPath := filepath.Join(tmpDir, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	// Load the config
	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Verify parsed values
	if cfg.ProjectName != "testapp" {
		t.Errorf("expected project_name 'testapp', got '%s'", cfg.ProjectName)
	}

	if len(cfg.Services) != 2 {
		t.Errorf("expected 2 services, got %d", len(cfg.Services))
	}

	if cfg.Services[0].Name != "postgres" {
		t.Errorf("expected first service name 'postgres', got '%s'", cfg.Services[0].Name)
	}

	if cfg.Services[0].BasePort != 5432 {
		t.Errorf("expected first service base_port 5432, got %d", cfg.Services[0].BasePort)
	}

	if cfg.Validation == nil {
		t.Error("expected validation to be set")
	} else if cfg.Validation.File != "docker-compose.yml" {
		t.Errorf("expected validation.file 'docker-compose.yml', got '%s'", cfg.Validation.File)
	}

	if len(cfg.CopyFiles) != 2 {
		t.Errorf("expected 2 copy_files, got %d", len(cfg.CopyFiles))
	}

	if cfg.Defaults.MaxWorktrees != 50 {
		t.Errorf("expected max_worktrees 50, got %d", cfg.Defaults.MaxWorktrees)
	}
}

func TestDiscover(t *testing.T) {
	// Create a nested directory structure
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	nestedDir := filepath.Join(tmpDir, "a", "b", "c")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nested dir: %v", err)
	}

	// Write config in the root
	configContent := `
project_name: testapp
services:
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
env_files:
  write_to: .env.local
`
	configPath := filepath.Join(tmpDir, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	// Change to nested directory
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}
	defer os.Chdir(oldWd)

	if err := os.Chdir(nestedDir); err != nil {
		t.Fatalf("failed to change directory: %v", err)
	}

	// Discover should find the config
	found, err := Discover()
	if err != nil {
		t.Fatalf("failed to discover config: %v", err)
	}

	// Resolve symlinks for comparison (macOS /var -> /private/var)
	expectedPath, _ := filepath.EvalSymlinks(configPath)
	foundPath, _ := filepath.EvalSymlinks(found)
	if foundPath != expectedPath {
		t.Errorf("expected config path '%s', got '%s'", expectedPath, foundPath)
	}
}

func TestDiscoverNotFound(t *testing.T) {
	// Create a temp directory without a config file
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Change to the temp directory
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}
	defer os.Chdir(oldWd)

	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("failed to change directory: %v", err)
	}

	// Discover should fail
	_, err = Discover()
	if err == nil {
		t.Error("expected error when config not found, got nil")
	}
}

func TestGetWorktreeIDVar(t *testing.T) {
	cfg := &Config{
		EnvFiles: EnvFiles{WorktreeIDVar: "CUSTOM_ID"},
	}
	if cfg.GetWorktreeIDVar() != "CUSTOM_ID" {
		t.Errorf("expected 'CUSTOM_ID', got '%s'", cfg.GetWorktreeIDVar())
	}

	cfg.EnvFiles.WorktreeIDVar = ""
	if cfg.GetWorktreeIDVar() != "WORKTREE_ID" {
		t.Errorf("expected default 'WORKTREE_ID', got '%s'", cfg.GetWorktreeIDVar())
	}
}

func TestGetMaxWorktrees(t *testing.T) {
	cfg := &Config{
		Defaults: Defaults{MaxWorktrees: 50},
	}
	if cfg.GetMaxWorktrees() != 50 {
		t.Errorf("expected 50, got %d", cfg.GetMaxWorktrees())
	}

	cfg.Defaults.MaxWorktrees = 0
	if cfg.GetMaxWorktrees() != 100 {
		t.Errorf("expected default 100, got %d", cfg.GetMaxWorktrees())
	}
}

func TestGetDirectoryPattern(t *testing.T) {
	cfg := &Config{
		Defaults: Defaults{DirectoryPattern: "../custom-{id}"},
	}
	if cfg.GetDirectoryPattern() != "../custom-{id}" {
		t.Errorf("expected '../custom-{id}', got '%s'", cfg.GetDirectoryPattern())
	}

	cfg.Defaults.DirectoryPattern = ""
	if cfg.GetDirectoryPattern() != "../{project_name}-{id}" {
		t.Errorf("expected default '../{project_name}-{id}', got '%s'", cfg.GetDirectoryPattern())
	}
}

func TestGetSetupCommands(t *testing.T) {
	tests := []struct {
		name     string
		config   *Config
		expected []string
	}{
		{
			name: "setup_commands array takes precedence",
			config: &Config{
				SetupCmd:  "single command",
				SetupCmds: []string{"cmd1", "cmd2"},
			},
			expected: []string{"cmd1", "cmd2"},
		},
		{
			name: "falls back to setup_command string",
			config: &Config{
				SetupCmd: "single command",
			},
			expected: []string{"single command"},
		},
		{
			name:     "returns nil when neither set",
			config:   &Config{},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.GetSetupCommands()
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d commands, got %d", len(tt.expected), len(result))
				return
			}
			for i, cmd := range result {
				if cmd != tt.expected[i] {
					t.Errorf("expected command[%d] '%s', got '%s'", i, tt.expected[i], cmd)
				}
			}
		})
	}
}

func TestServicePortCount(t *testing.T) {
	svc := &Service{
		Name:      "test",
		BasePort:  5000,
		EnvVar:    "TEST_PORT",
		PortCount: 3,
	}
	if svc.GetPortCount() != 3 {
		t.Errorf("expected port count 3, got %d", svc.GetPortCount())
	}

	svc.PortCount = 0
	if svc.GetPortCount() != 1 {
		t.Errorf("expected default port count 1, got %d", svc.GetPortCount())
	}
}

func TestServiceDependsOnValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid depends_on reference",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
					{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT", DependsOn: []string{"postgres"}},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: false,
		},
		{
			name: "invalid depends_on reference",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT", DependsOn: []string{"nonexistent"}},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
			},
			wantErr: true,
			errMsg:  "service[0] (redis): depends_on references unknown service 'nonexistent'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing '%s', got nil", tt.errMsg)
				} else if err.Error() != tt.errMsg {
					t.Errorf("expected error '%s', got '%s'", tt.errMsg, err.Error())
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestPortOverflowValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
	}{
		{
			name: "valid port range",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "web", BasePort: 3000, EnvVar: "WEB_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
				Defaults: Defaults{MaxWorktrees: 100},
			},
			wantErr: false,
		},
		{
			name: "port overflow with high base port",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "web", BasePort: 65500, EnvVar: "WEB_PORT"},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
				Defaults: Defaults{MaxWorktrees: 100},
			},
			wantErr: true,
		},
		{
			name: "port overflow with high port_count",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "web", BasePort: 60000, EnvVar: "WEB_PORT", PortCount: 10},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
				Defaults: Defaults{MaxWorktrees: 60}, // 60000 + (60 * 10) = 60600, still okay
			},
			wantErr: false, // 60600 < 65535, so this is valid
		},
		{
			name: "port overflow with high port_count and worktrees",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "web", BasePort: 60000, EnvVar: "WEB_PORT", PortCount: 10},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
				Defaults: Defaults{MaxWorktrees: 100}, // 60000 + (100 * 10) = 61000, still okay
			},
			wantErr: false,
		},
		{
			name: "actual port overflow with port_count",
			config: &Config{
				ProjectName: "myapp",
				Services: []Service{
					{Name: "web", BasePort: 64000, EnvVar: "WEB_PORT", PortCount: 20},
				},
				EnvFiles: EnvFiles{WriteTo: ".env.local"},
				Defaults: Defaults{MaxWorktrees: 100}, // 64000 + (100 * 20) = 66000 > 65535
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr && err == nil {
				t.Error("expected port overflow error, got nil")
			} else if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestConfigExtends(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Write base config file
	baseContent := `
version: "1"
project_name: baseapp
services:
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
env_files:
  write_to: .env.local
defaults:
  max_worktrees: 50
`
	basePath := filepath.Join(tmpDir, "base.worktree.yaml")
	if err := os.WriteFile(basePath, []byte(baseContent), 0644); err != nil {
		t.Fatalf("failed to write base config: %v", err)
	}

	// Write child config that extends base
	childContent := `
extends: base.worktree.yaml
project_name: childapp
services:
  - name: redis
    base_port: 6379
    env_var: REDIS_PORT
`
	childPath := filepath.Join(tmpDir, ConfigFileName)
	if err := os.WriteFile(childPath, []byte(childContent), 0644); err != nil {
		t.Fatalf("failed to write child config: %v", err)
	}

	// Load the child config
	cfg, err := Load(childPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Verify inheritance - child overrides project_name and services
	if cfg.ProjectName != "childapp" {
		t.Errorf("expected project_name 'childapp', got '%s'", cfg.ProjectName)
	}

	// Services should be overridden (not merged)
	if len(cfg.Services) != 1 {
		t.Errorf("expected 1 service (override), got %d", len(cfg.Services))
	}
	if cfg.Services[0].Name != "redis" {
		t.Errorf("expected service name 'redis', got '%s'", cfg.Services[0].Name)
	}

	// Defaults should be inherited from base
	if cfg.Defaults.MaxWorktrees != 50 {
		t.Errorf("expected max_worktrees 50 (from base), got %d", cfg.Defaults.MaxWorktrees)
	}
}

func TestHooksConfig(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Write config with hooks
	configContent := `
version: "1"
project_name: testapp
services:
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
env_files:
  write_to: .env.local
hooks:
  post_create: "echo 'worktree created'"
  pre_delete: "docker compose down"
`
	configPath := filepath.Join(tmpDir, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	// Load the config
	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Verify hooks
	if cfg.Hooks.PostCreate != "echo 'worktree created'" {
		t.Errorf("expected post_create hook, got '%s'", cfg.Hooks.PostCreate)
	}
	if cfg.Hooks.PreDelete != "docker compose down" {
		t.Errorf("expected pre_delete hook, got '%s'", cfg.Hooks.PreDelete)
	}
}

func TestSetupCommandsArray(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "worktree-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Write config with setup_commands array
	configContent := `
version: "1"
project_name: testapp
services:
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
env_files:
  write_to: .env.local
setup_commands:
  - bundle install
  - bin/rails db:setup
  - yarn install
`
	configPath := filepath.Join(tmpDir, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	// Load the config
	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Verify setup_commands
	cmds := cfg.GetSetupCommands()
	if len(cmds) != 3 {
		t.Fatalf("expected 3 setup commands, got %d", len(cmds))
	}
	expected := []string{"bundle install", "bin/rails db:setup", "yarn install"}
	for i, cmd := range cmds {
		if cmd != expected[i] {
			t.Errorf("expected command[%d] '%s', got '%s'", i, expected[i], cmd)
		}
	}
}

func TestValidateHookPath(t *testing.T) {
	tests := []struct {
		name     string
		hookPath string
		wantErr  bool
		errMsg   string
	}{
		{
			name:     "empty path is valid",
			hookPath: "",
			wantErr:  false,
		},
		{
			name:     "simple relative path is valid",
			hookPath: "scripts/setup.sh",
			wantErr:  false,
		},
		{
			name:     "nested relative path is valid",
			hookPath: "hooks/post-create/run.sh",
			wantErr:  false,
		},
		{
			name:     "current directory path is valid",
			hookPath: "./scripts/setup.sh",
			wantErr:  false,
		},
		{
			name:     "absolute path is rejected",
			hookPath: "/etc/passwd",
			wantErr:  true,
			errMsg:   "hook path must be relative: /etc/passwd",
		},
		{
			name:     "parent traversal is rejected",
			hookPath: "../evil.sh",
			wantErr:  true,
			errMsg:   "hook path cannot traverse outside worktree: ../evil.sh",
		},
		{
			name:     "deep parent traversal is rejected",
			hookPath: "../../malicious.sh",
			wantErr:  true,
			errMsg:   "hook path cannot traverse outside worktree: ../../malicious.sh",
		},
		{
			name:     "hidden parent traversal is rejected",
			hookPath: "scripts/../../../evil.sh",
			wantErr:  true,
			errMsg:   "hook path cannot traverse outside worktree: scripts/../../../evil.sh",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateHookPath(tt.hookPath)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing '%s', got nil", tt.errMsg)
				} else if err.Error() != tt.errMsg {
					t.Errorf("expected error '%s', got '%s'", tt.errMsg, err.Error())
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestConfigValidation_HookPaths(t *testing.T) {
	baseConfig := func() *Config {
		return &Config{
			ProjectName: "myapp",
			Services: []Service{
				{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
			},
			EnvFiles: EnvFiles{WriteTo: ".env.local"},
		}
	}

	tests := []struct {
		name        string
		postCreate  string
		preDelete   string
		wantErr     bool
		errContains string
	}{
		{
			name:       "valid hook paths",
			postCreate: "scripts/setup.sh",
			preDelete:  "scripts/cleanup.sh",
			wantErr:    false,
		},
		{
			name:        "post_create with path traversal",
			postCreate:  "../evil.sh",
			wantErr:     true,
			errContains: "hooks.post_create",
		},
		{
			name:        "pre_delete with path traversal",
			preDelete:   "../../malicious.sh",
			wantErr:     true,
			errContains: "hooks.pre_delete",
		},
		{
			name:        "post_create with absolute path",
			postCreate:  "/bin/bash",
			wantErr:     true,
			errContains: "hooks.post_create",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := baseConfig()
			cfg.Hooks.PostCreate = tt.postCreate
			cfg.Hooks.PreDelete = tt.preDelete

			err := cfg.Validate()
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing '%s', got nil", tt.errContains)
				} else if !contains(err.Error(), tt.errContains) {
					t.Errorf("expected error to contain '%s', got '%s'", tt.errContains, err.Error())
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// contains checks if s contains substr
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
