package shell

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultExecutor(t *testing.T) {
	executor := DefaultExecutor()

	if executor.Shell == "" {
		t.Error("expected Shell to be set")
	}

	if executor.ShellArg == "" {
		t.Error("expected ShellArg to be set")
	}
}

func TestDetectShell(t *testing.T) {
	shell := detectShell()

	if runtime.GOOS == "windows" {
		validShells := []string{"pwsh", "powershell", "cmd"}
		found := false
		for _, valid := range validShells {
			if shell == valid {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected Windows shell to be one of %v, got %s", validShells, shell)
		}
	} else {
		// Unix-like systems should use sh or a valid shell from SHELL env
		if !strings.HasSuffix(shell, "sh") && shell != "/bin/sh" {
			t.Logf("detected shell: %s (this is OK if SHELL is set)", shell)
		}
	}
}

func TestDetectShellArg(t *testing.T) {
	arg := detectShellArg()

	if runtime.GOOS == "windows" {
		validArgs := []string{"-Command", "/C"}
		found := false
		for _, valid := range validArgs {
			if arg == valid {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected Windows shell arg to be one of %v, got %s", validArgs, arg)
		}
	} else {
		if arg != "-c" {
			t.Errorf("expected Unix shell arg to be -c, got %s", arg)
		}
	}
}

func TestExecutorCommand(t *testing.T) {
	executor := DefaultExecutor()
	ctx := context.Background()

	cmd := executor.Command(ctx, "echo hello")

	if cmd.Path == "" {
		t.Error("expected cmd.Path to be set")
	}

	// Check that args include shell arg and command
	if len(cmd.Args) < 3 {
		t.Errorf("expected at least 3 args, got %d: %v", len(cmd.Args), cmd.Args)
	}
}

func TestExecutorRun(t *testing.T) {
	executor := DefaultExecutor()
	ctx := context.Background()

	tmpDir, err := os.MkdirTemp("", "shell-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Run a simple echo command
	var cmdStr string
	if runtime.GOOS == "windows" {
		cmdStr = "echo hello"
	} else {
		cmdStr = "echo hello"
	}

	err = executor.RunQuiet(ctx, tmpDir, cmdStr)
	if err != nil {
		t.Errorf("RunQuiet failed: %v", err)
	}
}

func TestExecutorRunOutput(t *testing.T) {
	executor := DefaultExecutor()
	ctx := context.Background()

	tmpDir, err := os.MkdirTemp("", "shell-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Run a simple echo command
	var cmdStr string
	if runtime.GOOS == "windows" {
		cmdStr = "echo hello"
	} else {
		cmdStr = "echo hello"
	}

	output, err := executor.RunOutput(ctx, tmpDir, cmdStr)
	if err != nil {
		t.Errorf("RunOutput failed: %v", err)
	}

	if !strings.Contains(string(output), "hello") {
		t.Errorf("expected output to contain 'hello', got: %s", string(output))
	}
}

func TestExecutorIsAvailable(t *testing.T) {
	executor := DefaultExecutor()

	if !executor.IsAvailable() {
		t.Error("expected default shell to be available")
	}
}

func TestGetShell(t *testing.T) {
	executor := DefaultExecutor()

	shell := executor.GetShell()
	if shell != executor.Shell {
		t.Errorf("GetShell() = %s, expected %s", shell, executor.Shell)
	}
}

func TestGetShellArg(t *testing.T) {
	executor := DefaultExecutor()

	arg := executor.GetShellArg()
	if arg != executor.ShellArg {
		t.Errorf("GetShellArg() = %s, expected %s", arg, executor.ShellArg)
	}
}

func TestCustomExecutor(t *testing.T) {
	// Test that we can create a custom executor
	executor := &Executor{
		Shell:    "/bin/bash",
		ShellArg: "-c",
	}

	if executor.Shell != "/bin/bash" {
		t.Errorf("expected Shell to be /bin/bash, got %s", executor.Shell)
	}

	if executor.ShellArg != "-c" {
		t.Errorf("expected ShellArg to be -c, got %s", executor.ShellArg)
	}
}
