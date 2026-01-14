package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/craigisrael/worktree-cli/internal/config"
	"github.com/craigisrael/worktree-cli/internal/ui"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	initTemplate string
	initForce    bool
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a worktree configuration file",
	Long: `Create a .worktree.yaml configuration file interactively.

This command guides you through setting up:
  - Project name
  - Services with port assignments
  - Environment file locations
  - Setup commands
  - Docker configuration

Examples:
  worktree init                    # Interactive setup
  worktree init --template=rails   # Use Rails template
  worktree init --force            # Overwrite existing config

Available templates:
  rails    - Ruby on Rails application
  node     - Node.js/Express application
  go       - Go application
  python   - Python/Django application`,
	RunE: runInit,
}

func init() {
	initCmd.Flags().StringVar(&initTemplate, "template", "", "Use a predefined template (rails, node, go, python)")
	initCmd.Flags().BoolVar(&initForce, "force", false, "Overwrite existing configuration")
	rootCmd.AddCommand(initCmd)
}

// Template configurations
var templates = map[string]config.Config{
	"rails": {
		Version:     "1",
		ProjectName: "",
		Services: []config.Service{
			{Name: "app", BasePort: 3000, EnvVar: "PORT"},
			{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
			{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT"},
			{Name: "webpack", BasePort: 3035, EnvVar: "WEBPACK_PORT"},
		},
		EnvFiles: config.EnvFiles{
			ReadFrom: []string{".env", ".env.local"},
			WriteTo:  ".env.local",
		},
		SetupCmds: []string{
			"bundle install",
			"yarn install",
			"bin/rails db:create db:migrate",
		},
		Docker: config.Docker{
			ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
			ContainerPrefix:       "{project_name}-{id}-",
		},
	},
	"node": {
		Version:     "1",
		ProjectName: "",
		Services: []config.Service{
			{Name: "app", BasePort: 3000, EnvVar: "PORT"},
			{Name: "postgres", BasePort: 5432, EnvVar: "DATABASE_PORT"},
			{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT"},
		},
		EnvFiles: config.EnvFiles{
			ReadFrom: []string{".env", ".env.local"},
			WriteTo:  ".env.local",
		},
		SetupCmds: []string{
			"npm install",
			"npm run db:migrate",
		},
		Docker: config.Docker{
			ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
			ContainerPrefix:       "{project_name}-{id}-",
		},
	},
	"go": {
		Version:     "1",
		ProjectName: "",
		Services: []config.Service{
			{Name: "app", BasePort: 8080, EnvVar: "PORT"},
			{Name: "postgres", BasePort: 5432, EnvVar: "DATABASE_PORT"},
			{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT"},
		},
		EnvFiles: config.EnvFiles{
			ReadFrom: []string{".env", ".env.local"},
			WriteTo:  ".env.local",
		},
		SetupCmds: []string{
			"go mod download",
			"go build ./...",
		},
		Docker: config.Docker{
			ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
			ContainerPrefix:       "{project_name}-{id}-",
		},
	},
	"python": {
		Version:     "1",
		ProjectName: "",
		Services: []config.Service{
			{Name: "app", BasePort: 8000, EnvVar: "PORT"},
			{Name: "postgres", BasePort: 5432, EnvVar: "DATABASE_PORT"},
			{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT"},
		},
		EnvFiles: config.EnvFiles{
			ReadFrom: []string{".env", ".env.local"},
			WriteTo:  ".env.local",
		},
		SetupCmds: []string{
			"pip install -r requirements.txt",
			"python manage.py migrate",
		},
		Docker: config.Docker{
			ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
			ContainerPrefix:       "{project_name}-{id}-",
		},
	},
}

func runInit(cmd *cobra.Command, args []string) error {
	writer := ui.NewWriter(noColor, jsonOutput, quiet)
	prompter := ui.NewPrompter(false)

	// Check if config already exists
	configPath := ".worktree.yaml"
	if _, err := os.Stat(configPath); err == nil && !initForce {
		return fmt.Errorf("configuration file already exists: %s (use --force to overwrite)", configPath)
	}

	var cfg config.Config

	// Use template if provided
	if initTemplate != "" {
		tmpl, ok := templates[initTemplate]
		if !ok {
			return fmt.Errorf("unknown template: %s (available: rails, node, go, python)", initTemplate)
		}
		cfg = tmpl
		writer.Info("Using template: %s", initTemplate)
	} else {
		// Initialize default config
		cfg = config.Config{
			Version: "1",
			EnvFiles: config.EnvFiles{
				ReadFrom: []string{".env", ".env.local"},
				WriteTo:  ".env.local",
			},
			Docker: config.Docker{
				ComposeProjectNameVar: "COMPOSE_PROJECT_NAME",
				ContainerPrefix:       "{project_name}-{id}-",
			},
		}
	}

	// Prompt for project name
	defaultName := filepath.Base(mustGetwd())
	projectName, err := prompter.PromptString(
		"Project name",
		"Enter a name for this project (used in Docker naming)",
		defaultName,
		func(s string) error {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("project name cannot be empty")
			}
			return nil
		},
	)
	if err != nil {
		return err
	}
	cfg.ProjectName = projectName

	// If no template, prompt for services
	if initTemplate == "" {
		writer.Println("")
		writer.Info("Add services (ports that vary per worktree)")
		writer.Dim("Common services: app, postgres, redis, webpack, etc.")
		writer.Println("")

		cfg.Services, err = promptServices(prompter, writer)
		if err != nil {
			return err
		}

		// Prompt for setup commands
		writer.Println("")
		setupCmd, err := prompter.PromptString(
			"Setup command",
			"Command to run after creating a worktree (or leave empty)",
			"",
			nil,
		)
		if err != nil {
			return err
		}
		if setupCmd != "" {
			cfg.SetupCmds = []string{setupCmd}
		}
	}

	// Validate the config
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Generate YAML
	yamlContent, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to generate YAML: %w", err)
	}

	// Write config file
	if err := os.WriteFile(configPath, yamlContent, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	writer.Println("")
	writer.Success("Created %s", configPath)
	writer.Println("")

	// Show summary
	summary := ui.NewSummaryBox("Configuration Summary")
	summary.AddItem("Project", cfg.ProjectName)
	summary.AddItem("Services", strconv.Itoa(len(cfg.Services)))
	summary.AddItem("Env file", cfg.EnvFiles.WriteTo)
	setupCmds := cfg.GetSetupCommands()
	if len(setupCmds) > 0 {
		summary.AddItem("Setup", setupCmds[0])
	}
	summary.Render()

	// Offer to add to .gitignore
	if shouldAddToGitignore(prompter) {
		if err := addToGitignore(".env.local"); err != nil {
			writer.Warning("Failed to update .gitignore: %v", err)
		} else {
			writer.Success("Added .env.local to .gitignore")
		}
	}

	writer.Println("")
	writer.Info("Next steps:")
	writer.Println("  1. Review and customize %s", configPath)
	writer.Println("  2. Run 'worktree create' to create your first worktree")

	return nil
}

func promptServices(prompter *ui.Prompter, writer *ui.Writer) ([]config.Service, error) {
	var services []config.Service

	for {
		// Prompt for service name
		name, err := prompter.PromptString(
			"Service name",
			"Enter service name (or leave empty to finish)",
			"",
			nil,
		)
		if err != nil {
			return nil, err
		}

		if name == "" {
			break
		}

		// Suggest default port based on common service names
		defaultPort := suggestPort(name)

		// Prompt for base port
		portStr, err := prompter.PromptString(
			"Base port",
			fmt.Sprintf("Base port for %s", name),
			strconv.Itoa(defaultPort),
			func(s string) error {
				port, err := strconv.Atoi(s)
				if err != nil {
					return fmt.Errorf("must be a number")
				}
				if port < 1 || port > 65535 {
					return fmt.Errorf("port must be between 1 and 65535")
				}
				return nil
			},
		)
		if err != nil {
			return nil, err
		}
		port, _ := strconv.Atoi(portStr)

		// Suggest env var name
		defaultEnvVar := strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_PORT"

		// Prompt for env var
		envVar, err := prompter.PromptString(
			"Environment variable",
			fmt.Sprintf("Environment variable for %s port", name),
			defaultEnvVar,
			func(s string) error {
				if strings.TrimSpace(s) == "" {
					return fmt.Errorf("environment variable cannot be empty")
				}
				return nil
			},
		)
		if err != nil {
			return nil, err
		}

		services = append(services, config.Service{
			Name:     name,
			BasePort: port,
			EnvVar:   envVar,
		})

		writer.Success("Added service: %s (port %d, %s)", name, port, envVar)
	}

	if len(services) == 0 {
		// Add default service
		services = append(services, config.Service{
			Name:     "app",
			BasePort: 3000,
			EnvVar:   "PORT",
		})
		writer.Info("Added default service: app (port 3000, PORT)")
	}

	return services, nil
}

func suggestPort(name string) int {
	portMap := map[string]int{
		"app":        3000,
		"web":        3000,
		"api":        3000,
		"server":     3000,
		"frontend":   3000,
		"backend":    8080,
		"postgres":   5432,
		"postgresql": 5432,
		"mysql":      3306,
		"mariadb":    3306,
		"redis":      6379,
		"mongo":      27017,
		"mongodb":    27017,
		"webpack":    3035,
		"vite":       5173,
		"storybook":  6006,
	}

	name = strings.ToLower(name)
	if port, ok := portMap[name]; ok {
		return port
	}
	return 3000
}

func shouldAddToGitignore(prompter *ui.Prompter) bool {
	// Check if .gitignore exists and if .env.local is already in it
	content, err := os.ReadFile(".gitignore")
	if err != nil {
		return false
	}

	if strings.Contains(string(content), ".env.local") {
		return false
	}

	confirmed, _ := prompter.PromptConfirm(
		"Add .env.local to .gitignore?",
		"This prevents worktree-specific env files from being committed",
		true,
	)
	return confirmed
}

func addToGitignore(pattern string) error {
	f, err := os.OpenFile(".gitignore", os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.WriteString("\n# Worktree-specific environment\n" + pattern + "\n")
	return err
}

func mustGetwd() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "myproject"
	}
	return cwd
}
