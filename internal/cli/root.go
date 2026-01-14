package cli

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
)

var (
	// Version is set at build time
	Version = "dev"

	// Flags
	cfgFile    string
	verbose    bool
	noColor    bool
	jsonOutput bool
	quiet      bool

	// Logger is the global structured logger
	Logger *slog.Logger
)

var rootCmd = &cobra.Command{
	Use:   "worktree",
	Short: "Manage git worktrees with isolated development environments",
	Long: `worktree is a CLI tool for managing git worktrees with isolated development
environments. It handles port allocation, Docker container management, and
delegates project-specific setup to user-configured commands.

Each worktree gets a unique ID (1-100) with calculated port offsets:
  port = base_port + worktree_id

Configuration is read from .worktree.yaml in the project root.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the version number",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("worktree version %s\n", Version)
	},
}

func init() {
	cobra.OnInitialize(initLogger)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is .worktree.yaml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "disable colored output")
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "output in JSON format")
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "suppress non-essential output")

	rootCmd.AddCommand(versionCmd)
}

// initLogger sets up the structured logger based on flags
func initLogger() {
	var handler slog.Handler
	level := slog.LevelInfo

	if verbose {
		level = slog.LevelDebug
	}
	if quiet {
		level = slog.LevelError
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}

	if jsonOutput {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		handler = slog.NewTextHandler(os.Stderr, opts)
	}

	Logger = slog.New(handler)
	slog.SetDefault(Logger)
}

// Execute runs the root command
func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}

// GetConfigFile returns the config file path from flags
func GetConfigFile() string {
	return cfgFile
}

// IsVerbose returns whether verbose mode is enabled
func IsVerbose() bool {
	return verbose
}

// IsNoColor returns whether color output is disabled
func IsNoColor() bool {
	return noColor
}

// IsJSONOutput returns whether JSON output is enabled
func IsJSONOutput() bool {
	return jsonOutput
}

// IsQuiet returns whether quiet mode is enabled
func IsQuiet() bool {
	return quiet
}
