// Package shell provides cross-platform shell command execution.
//
// The package abstracts away platform-specific shell differences, allowing
// setup commands and hooks to work consistently across macOS, Linux, and Windows.
//
// On Unix-like systems (macOS, Linux), commands are executed via /bin/sh -c.
// On Windows, commands are executed via cmd.exe /C or PowerShell depending
// on availability and configuration.
package shell

import (
	"context"
	"os"
	"os/exec"
	"runtime"
)

// Executor provides methods for executing shell commands.
type Executor struct {
	// Shell is the path to the shell executable
	Shell string
	// ShellArg is the argument to pass the command (e.g., "-c" for sh, "/C" for cmd)
	ShellArg string
}

// DefaultExecutor returns a shell executor configured for the current platform.
func DefaultExecutor() *Executor {
	return &Executor{
		Shell:    detectShell(),
		ShellArg: detectShellArg(),
	}
}

// detectShell returns the appropriate shell for the current platform.
func detectShell() string {
	if runtime.GOOS == "windows" {
		// Check for PowerShell first
		if _, err := exec.LookPath("pwsh"); err == nil {
			return "pwsh"
		}
		// Fall back to PowerShell (Windows built-in)
		if _, err := exec.LookPath("powershell"); err == nil {
			return "powershell"
		}
		// Last resort: cmd.exe
		return "cmd"
	}

	// Unix-like systems: prefer sh, but check SHELL env for user preference
	if shell := os.Getenv("SHELL"); shell != "" {
		// Only use SHELL if it's a valid path
		if _, err := exec.LookPath(shell); err == nil {
			return shell
		}
	}

	// Default to /bin/sh which is POSIX standard
	return "/bin/sh"
}

// detectShellArg returns the appropriate command argument for the current platform.
func detectShellArg() string {
	if runtime.GOOS == "windows" {
		// Check which shell we're using
		shell := detectShell()
		switch shell {
		case "pwsh", "powershell":
			return "-Command"
		default:
			return "/C"
		}
	}
	return "-c"
}

// Command creates an exec.Cmd for running the given command string.
func (e *Executor) Command(ctx context.Context, cmdStr string) *exec.Cmd {
	return exec.CommandContext(ctx, e.Shell, e.ShellArg, cmdStr)
}

// Run executes a command string and returns any error.
func (e *Executor) Run(ctx context.Context, workDir, cmdStr string) error {
	cmd := e.Command(ctx, cmdStr)
	cmd.Dir = workDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	return cmd.Run()
}

// RunQuiet executes a command string without attaching to stdio.
func (e *Executor) RunQuiet(ctx context.Context, workDir, cmdStr string) error {
	cmd := e.Command(ctx, cmdStr)
	cmd.Dir = workDir

	return cmd.Run()
}

// RunOutput executes a command string and returns the combined output.
func (e *Executor) RunOutput(ctx context.Context, workDir, cmdStr string) ([]byte, error) {
	cmd := e.Command(ctx, cmdStr)
	cmd.Dir = workDir

	return cmd.CombinedOutput()
}

// GetShell returns the shell path that will be used.
func (e *Executor) GetShell() string {
	return e.Shell
}

// GetShellArg returns the shell argument that will be used.
func (e *Executor) GetShellArg() string {
	return e.ShellArg
}

// IsAvailable checks if the configured shell is available.
func (e *Executor) IsAvailable() bool {
	_, err := exec.LookPath(e.Shell)
	return err == nil
}
