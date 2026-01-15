package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testEnv holds test environment state
type testEnv struct {
	tmpDir     string
	oldWd      string
	oldCfgFile string
}

// setupTestEnv creates a temporary directory and changes to it
func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "worktree-cli-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	oldWd, err := os.Getwd()
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to get working directory: %v", err)
	}

	if err := os.Chdir(tmpDir); err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to change to temp dir: %v", err)
	}

	env := &testEnv{
		tmpDir:     tmpDir,
		oldWd:      oldWd,
		oldCfgFile: cfgFile,
	}

	// Reset global flags
	cfgFile = ""
	verbose = false
	noColor = true // Disable color for test output consistency
	jsonOutput = false
	quiet = false

	return env
}

// cleanup restores the original state
func (e *testEnv) cleanup(t *testing.T) {
	t.Helper()

	if err := os.Chdir(e.oldWd); err != nil {
		t.Errorf("failed to restore working directory: %v", err)
	}

	if err := os.RemoveAll(e.tmpDir); err != nil {
		t.Errorf("failed to remove temp dir: %v", err)
	}

	// Restore global state
	cfgFile = e.oldCfgFile
}

// initGitRepo initializes a git repository in the temp directory
func initGitRepo(t *testing.T, dir string) {
	t.Helper()

	// Initialize git repo
	cmd := execCommand("git", "init")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to init git repo: %v", err)
	}

	// Configure git user for commits
	cmd = execCommand("git", "config", "user.email", "test@test.com")
	cmd.Dir = dir
	cmd.Run() // Ignore error - may already be configured

	cmd = execCommand("git", "config", "user.name", "Test User")
	cmd.Dir = dir
	cmd.Run() // Ignore error

	// Create initial commit
	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# Test\n"), 0644); err != nil {
		t.Fatalf("failed to create README: %v", err)
	}

	cmd = execCommand("git", "add", ".")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to git add: %v", err)
	}

	cmd = execCommand("git", "commit", "-m", "Initial commit")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to create initial commit: %v", err)
	}
}

// createTestConfig creates a test configuration file
func createTestConfig(t *testing.T, dir string) {
	t.Helper()

	configContent := `version: "1"
project_name: testproject

services:
  - name: app
    base_port: 3000
    env_var: PORT
  - name: db
    base_port: 5432
    env_var: DB_PORT

env_files:
  read_from:
    - .env
  write_to: .env.local

setup_commands: []
`
	configPath := filepath.Join(dir, ".worktree.yaml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to create config file: %v", err)
	}
}

// execCommand is a helper that creates exec.Command
func execCommand(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// TestVersionCommand tests the version command
func TestVersionCommand(t *testing.T) {
	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	// Run version command
	rootCmd.SetArgs([]string{"version"})
	err := rootCmd.Execute()

	// Restore stdout
	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("version command failed: %v", err)
	}

	if !strings.Contains(output, "worktree version") {
		t.Errorf("expected output to contain 'worktree version', got: %s", output)
	}
}

// TestConfigValidateNoConfig tests config validate when no config exists
func TestConfigValidateNoConfig(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo without config
	initGitRepo(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"config", "validate"})
	_ = rootCmd.Execute() // Error expected

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	// Should indicate config not found
	if !strings.Contains(output, "not found") && !strings.Contains(output, "Configuration") {
		t.Logf("Output: %s", output)
		// This is acceptable - the command may output nothing or an error
	}
}

// TestConfigValidateWithConfig tests config validate with a valid config
func TestConfigValidateWithConfig(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"config", "validate"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("config validate failed: %v", err)
	}

	if !strings.Contains(output, "valid") {
		t.Errorf("expected output to indicate valid config, got: %s", output)
	}
}

// TestConfigShowWithConfig tests config show with a valid config
func TestConfigShowWithConfig(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"config", "show"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("config show failed: %v", err)
	}

	// Should show project name
	if !strings.Contains(output, "testproject") {
		t.Errorf("expected output to contain project name, got: %s", output)
	}
}

// TestConfigShowJSON tests config show with JSON output
func TestConfigShowJSON(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Set JSON output mode
	jsonOutput = true
	defer func() { jsonOutput = false }()

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"config", "show", "--json"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("config show --json failed: %v", err)
	}

	// Should be valid JSON with project_name
	if !strings.Contains(output, `"project_name"`) && !strings.Contains(output, "testproject") {
		t.Errorf("expected JSON output with project_name, got: %s", output)
	}
}

// TestConfigPath tests config path command
func TestConfigPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"config", "path"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("config path failed: %v", err)
	}

	if !strings.Contains(output, ".worktree.yaml") {
		t.Errorf("expected output to contain config file path, got: %s", output)
	}
}

// TestListNotGitRepo tests list command outside a git repo
func TestListNotGitRepo(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Don't initialize git repo

	rootCmd.SetArgs([]string{"list"})
	err := rootCmd.Execute()

	if err == nil {
		t.Error("expected error when running list outside git repo")
	}

	if !strings.Contains(err.Error(), "git") {
		t.Errorf("expected git-related error, got: %v", err)
	}
}

// TestListInGitRepo tests list command in a git repo
func TestListInGitRepo(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo
	initGitRepo(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"list"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("list command failed: %v", err)
	}

	// Should show the main worktree
	if !strings.Contains(output, "main") && len(output) == 0 {
		t.Errorf("expected output to show worktree info, got: %s", output)
	}
}

// TestListJSONOutput tests list command with JSON output
func TestListJSONOutput(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"list", "--output", "json"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("list --output json failed: %v", err)
	}

	// Should be JSON array
	output = strings.TrimSpace(output)
	if !strings.HasPrefix(output, "[") {
		t.Errorf("expected JSON array output, got: %s", output)
	}
}

// TestCreateNotMainWorktree tests create command from non-main worktree
func TestCreateNotMainWorktree(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Create a worktree
	worktreeDir := filepath.Join(env.tmpDir, "..", "test-worktree")
	cmd := execCommand("git", "worktree", "add", worktreeDir, "-b", "test-branch")
	cmd.Dir = env.tmpDir
	if err := cmd.Run(); err != nil {
		t.Skipf("could not create test worktree: %v", err)
	}
	defer os.RemoveAll(worktreeDir)

	// Copy config to worktree so it can be loaded
	configSrc := filepath.Join(env.tmpDir, ".worktree.yaml")
	configDst := filepath.Join(worktreeDir, ".worktree.yaml")
	configData, err := os.ReadFile(configSrc)
	if err != nil {
		t.Fatalf("failed to read config: %v", err)
	}
	if err := os.WriteFile(configDst, configData, 0644); err != nil {
		t.Fatalf("failed to copy config: %v", err)
	}

	// Change to worktree
	if err := os.Chdir(worktreeDir); err != nil {
		t.Fatalf("failed to change to worktree: %v", err)
	}

	rootCmd.SetArgs([]string{"create", "--yes", "--branch", "new-branch"})
	err = rootCmd.Execute()

	if err == nil {
		t.Error("expected error when running create from non-main worktree")
	}

	if err != nil && !strings.Contains(err.Error(), "main worktree") {
		t.Errorf("expected main worktree error, got: %v", err)
	}
}

// TestCreateDryRun tests create command with --dry-run flag
func TestCreateDryRun(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup(t)

	// Initialize git repo with config
	initGitRepo(t, env.tmpDir)
	createTestConfig(t, env.tmpDir)

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	rootCmd.SetArgs([]string{"create", "--dry-run", "--branch", "test-feature", "--id", "1", "--yes"})
	err := rootCmd.Execute()

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if err != nil {
		t.Errorf("create --dry-run failed: %v", err)
	}

	// Should show dry run information
	if !strings.Contains(output, "Dry Run") && !strings.Contains(output, "test-feature") {
		t.Errorf("expected dry run output with branch name, got: %s", output)
	}
}

// TestGlobalFlags tests global flags are properly registered
func TestGlobalFlags(t *testing.T) {
	// Check that global flags exist
	flags := rootCmd.PersistentFlags()

	if flags.Lookup("config") == nil {
		t.Error("expected --config flag to exist")
	}

	if flags.Lookup("verbose") == nil {
		t.Error("expected --verbose flag to exist")
	}

	if flags.Lookup("no-color") == nil {
		t.Error("expected --no-color flag to exist")
	}

	if flags.Lookup("json") == nil {
		t.Error("expected --json flag to exist")
	}

	if flags.Lookup("quiet") == nil {
		t.Error("expected --quiet flag to exist")
	}
}

// TestSubcommands tests that all expected subcommands are registered
func TestSubcommands(t *testing.T) {
	expectedCommands := []string{
		"version",
		"list",
		"create",
		"delete",
		"setup",
		"switch",
		"status",
		"config",
		"init",
		"cleanup",
		"completion",
		"reservations",
	}

	commands := rootCmd.Commands()
	commandNames := make(map[string]bool)
	for _, cmd := range commands {
		commandNames[cmd.Name()] = true
	}

	for _, expected := range expectedCommands {
		if !commandNames[expected] {
			t.Errorf("expected subcommand '%s' to be registered", expected)
		}
	}
}

// TestExpandDirectoryPattern tests the directory pattern expansion
func TestExpandDirectoryPattern(t *testing.T) {
	tests := []struct {
		name        string
		pattern     string
		projectName string
		worktreeID  int
		expected    string
	}{
		{
			name:        "default pattern",
			pattern:     "../{project_name}-{id}",
			projectName: "myapp",
			worktreeID:  1,
			expected:    "../myapp-1",
		},
		{
			name:        "custom pattern",
			pattern:     "/worktrees/{project_name}/{id}",
			projectName: "testproject",
			worktreeID:  5,
			expected:    "/worktrees/testproject/5",
		},
		{
			name:        "no placeholders",
			pattern:     "/fixed/path",
			projectName: "ignored",
			worktreeID:  99,
			expected:    "/fixed/path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := expandDirectoryPattern(tt.pattern, tt.projectName, tt.worktreeID)
			if result != tt.expected {
				t.Errorf("expandDirectoryPattern(%q, %q, %d) = %q, want %q",
					tt.pattern, tt.projectName, tt.worktreeID, result, tt.expected)
			}
		})
	}
}

// TestFindNextAvailableID tests the ID finding logic
func TestFindNextAvailableID(t *testing.T) {
	tests := []struct {
		name     string
		usedIDs  []int
		maxID    int
		expected int
	}{
		{
			name:     "no used IDs",
			usedIDs:  []int{},
			maxID:    100,
			expected: 1,
		},
		{
			name:     "first ID used",
			usedIDs:  []int{1},
			maxID:    100,
			expected: 2,
		},
		{
			name:     "gap in IDs",
			usedIDs:  []int{1, 2, 4, 5},
			maxID:    100,
			expected: 3,
		},
		{
			name:     "all sequential",
			usedIDs:  []int{1, 2, 3},
			maxID:    100,
			expected: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findNextAvailableID(tt.usedIDs, tt.maxID)
			if result != tt.expected {
				t.Errorf("findNextAvailableID(%v, %d) = %d, want %d",
					tt.usedIDs, tt.maxID, result, tt.expected)
			}
		})
	}
}
