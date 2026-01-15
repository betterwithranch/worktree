# worktree-cli

A CLI tool for managing git worktrees with isolated development environments. Handles port allocation, Docker container management, and delegates project-specific setup to user-configured commands.

## Features

- **Automatic Port Allocation**: Each worktree gets a unique ID (1-100) with calculated port offsets to avoid conflicts
- **Docker Integration**: Automatically manages containers, networks, and volumes per worktree
- **Configuration-Driven**: Simple YAML configuration with templates for common stacks
- **Cross-Platform**: Works on macOS, Linux, and Windows
- **Zero Dependencies**: Single binary with no runtime dependencies

## Installation

### Homebrew (macOS/Linux)

```bash
brew install craigisrael/tap/worktree-cli
```

### Go Install

```bash
go install github.com/craigisrael/worktree-cli/cmd/worktree@latest
```

### Binary Release

Download the latest release from the [Releases page](https://github.com/craigisrael/worktree-cli/releases) and add it to your PATH.

## Quick Start

### 1. Initialize Configuration

```bash
cd your-project
worktree init
```

Or use a template:

```bash
worktree init --template=rails
worktree init --template=node
worktree init --template=go
worktree init --template=python
```

### 2. Create a Worktree

```bash
worktree create
```

This will:
1. Prompt for a branch name
2. Assign a unique worktree ID
3. Create the git worktree
4. Copy credential files
5. Generate environment file with port assignments
6. Run setup commands

### 3. List Worktrees

```bash
worktree list
```

### 4. Switch Between Worktrees

```bash
worktree switch feature-branch
```

### 5. Delete a Worktree

```bash
worktree delete
```

## Configuration

Create a `.worktree.yaml` file in your project root:

```yaml
version: "1"
project_name: myapp

# Services with port assignments
services:
  - name: app
    base_port: 3000
    env_var: PORT
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
  - name: redis
    base_port: 6379
    env_var: REDIS_PORT

# Environment file configuration
env_files:
  read_from:
    - .env
    - .env.local
  write_to: .env.local

# Files to copy from main worktree
copy_files:
  - config/master.key
  - certs/

# Setup commands (run after worktree creation)
setup_commands:
  - bundle install
  - yarn install
  - bin/rails db:create db:migrate

# Docker configuration
docker:
  compose_project_name_var: COMPOSE_PROJECT_NAME
  container_prefix: "{project_name}-{id}-"
```

### Port Calculation

Ports are calculated as: `base_port + worktree_id`

For example, with worktree ID 2:
- app: 3000 + 2 = 3002
- postgres: 5432 + 2 = 5434
- redis: 6379 + 2 = 6381

## Commands

### worktree init

Create a configuration file interactively.

```bash
worktree init                    # Interactive setup
worktree init --template=rails   # Use Rails template
worktree init --force            # Overwrite existing config
```

### worktree create

Create a new worktree with full setup.

```bash
worktree create                              # Interactive mode
worktree create --branch feature/x --id 1    # Non-interactive
worktree create --dry-run                    # Preview changes
```

Flags:
- `--branch, -b`: Branch name to checkout or create
- `--id`: Worktree ID for port allocation (1-100)
- `--directory, -d`: Directory for the new worktree
- `--yes, -y`: Skip confirmation prompts
- `--dry-run`: Show what would be done without making changes

### worktree setup

Set up an existing worktree (run from within the worktree).

```bash
worktree setup
```

### worktree list

List all worktrees with port assignments.

```bash
worktree list                  # Table format
worktree list --output=json    # JSON format
worktree list --output=wide    # Extended info
worktree list --output=name    # Just names (for scripting)
```

### worktree status

Show status of the current worktree.

```bash
worktree status
worktree status --json
```

Displays:
- Current worktree ID and branch
- Port allocations and availability
- Docker container status
- Validation results

### worktree switch

Switch to another worktree with fuzzy matching.

```bash
worktree switch                   # Interactive selection
worktree switch feature           # Fuzzy match "feature"
worktree switch --print-path 1    # Print path only
```

### worktree delete

Delete a worktree and clean up resources.

```bash
worktree delete                  # Interactive selection
worktree delete --id 1 --yes     # Non-interactive
worktree delete --dry-run        # Preview changes
worktree delete --no-docker      # Skip Docker cleanup
```

### worktree cleanup

Clean up orphaned Docker resources.

```bash
worktree cleanup
worktree cleanup --dry-run
```

### worktree reservations

Manage port reservations.

```bash
worktree reservations list       # Show all reservations
worktree reservations prune      # Remove stale reservations
```

### worktree config

Manage configuration.

```bash
worktree config show             # Display configuration
worktree config show --raw       # Show raw YAML
worktree config validate         # Check for errors
worktree config path             # Show config file location
```

### worktree completion

Generate shell completion scripts.

```bash
# Bash
worktree completion bash > /etc/bash_completion.d/worktree

# Zsh
worktree completion zsh > "${fpath[1]}/_worktree"

# Fish
worktree completion fish > ~/.config/fish/completions/worktree.fish

# PowerShell
worktree completion powershell > worktree.ps1
```

## Shell Integration

Add this function to your shell profile for seamless directory switching:

```bash
# ~/.zshrc or ~/.bashrc
wt() { cd "$(worktree switch --print-path "$@")" }
```

Then use:

```bash
wt feature    # Switch to worktree matching "feature"
wt 1          # Switch to worktree with ID 1
```

## Configuration Reference

### Full Schema

```yaml
version: "1"

# Optional: inherit from a base config
extends: .worktree.base.yaml

# Required: project identifier
project_name: myapp

# Required: at least one service
services:
  - name: string          # Service name
    base_port: int        # Base port number (1-65535)
    env_var: string       # Environment variable name
    required: bool        # Fail if port unavailable (default: true)
    port_count: int       # Ports to reserve (default: 1)
    depends_on: [string]  # Services that must start first

# Environment file configuration
env_files:
  read_from: [string]     # Files to read env vars from
  write_to: string        # File to write worktree config
  worktree_id_var: string # Env var for worktree ID (default: WORKTREE_ID)

# Validation check
validation:
  file: string            # File to check
  contains: string        # String that must be present

# Files to copy from main worktree (supports globs)
copy_files: [string]

# Setup commands (array or single string)
setup_commands: [string]
setup_command: string     # Alternative: single command

# Docker configuration
docker:
  compose_project_name_var: string
  container_prefix: string    # Pattern: {project_name}, {id}
  network_pattern: string
  volume_pattern: string      # Regex pattern

# Hooks
hooks:
  post_create: string     # Script after worktree creation
  pre_delete: string      # Script before worktree deletion

# Defaults
defaults:
  directory_pattern: "../{project_name}-{id}"
  max_worktrees: 100
```

### Example Configurations

#### Rails Application

```yaml
version: "1"
project_name: myapp

services:
  - name: app
    base_port: 3000
    env_var: PORT
  - name: postgres
    base_port: 5432
    env_var: POSTGRES_PORT
  - name: redis
    base_port: 6379
    env_var: REDIS_PORT
  - name: webpack
    base_port: 3035
    env_var: WEBPACK_PORT

env_files:
  read_from: [.env, .env.local]
  write_to: .env.local

copy_files:
  - config/master.key
  - config/credentials/

setup_commands:
  - bundle install
  - yarn install
  - bin/rails db:create db:migrate

docker:
  compose_project_name_var: COMPOSE_PROJECT_NAME
  container_prefix: "{project_name}-{id}-"
```

#### Node.js Application

```yaml
version: "1"
project_name: myapi

services:
  - name: app
    base_port: 3000
    env_var: PORT
  - name: postgres
    base_port: 5432
    env_var: DATABASE_PORT
  - name: redis
    base_port: 6379
    env_var: REDIS_PORT

env_files:
  read_from: [.env, .env.local]
  write_to: .env.local

setup_commands:
  - npm install
  - npm run db:migrate

docker:
  compose_project_name_var: COMPOSE_PROJECT_NAME
  container_prefix: "{project_name}-{id}-"
```

## Global Flags

These flags work with all commands:

- `--config`: Path to config file (default: .worktree.yaml)
- `--verbose, -v`: Enable debug output
- `--quiet, -q`: Suppress non-essential output
- `--json`: Output in JSON format
- `--no-color`: Disable colored output

## Exit Codes

- `0`: Success
- `1`: Error
- `2`: User cancelled

## Troubleshooting

### Port Already in Use

If you see "port in use" errors:

```bash
# Check what's using the port
lsof -i :3001

# Kill the process
kill <PID>

# Or choose a different worktree ID
worktree create --id 5
```

### Stale Worktree

If a worktree directory was removed manually:

```bash
# List worktrees (stale ones will be marked)
worktree list

# Clean up stale references
worktree delete  # Select the stale worktree
```

### Docker Cleanup

If Docker resources are orphaned:

```bash
# List orphaned resources
worktree cleanup --dry-run

# Remove orphaned resources
worktree cleanup
```

### Configuration Issues

```bash
# Validate configuration
worktree config validate

# Show current configuration
worktree config show
```

## Migration from Shell Scripts

If you're migrating from custom worktree scripts:

1. Create `.worktree.yaml` based on your existing setup
2. Existing reservations in `~/.config/worktree/reservations.json` will be preserved
3. Existing worktrees will be detected via `git worktree list`
4. Run `worktree list` to verify

## Security Considerations

### Setup Commands

The `setup_commands` and `setup_command` fields in `.worktree.yaml` are executed via shell. This is intentional behavior since setup commands often need shell features like pipes, redirects, and environment variable expansion.

**Important:** Treat `.worktree.yaml` as executable code. Do not clone repositories with untrusted configs without reviewing them first.

To skip setup commands when working with untrusted repositories:

```bash
worktree create --no-setup
worktree setup --no-setup
```

### Hooks

The `hooks.post_create` and `hooks.pre_delete` fields specify scripts that are executed during worktree lifecycle events. These paths are validated to:

- Be relative paths (not absolute like `/etc/passwd`)
- Not traverse outside the worktree (no `../` prefixes)

### Config Inheritance

The `extends` field allows a config to inherit from a base config. This path is validated to prevent reading arbitrary files outside the project.

## Development

### Building

```bash
go build -o worktree ./cmd/worktree
```

### Testing

```bash
go test ./...
```

### Linting

```bash
golangci-lint run
```

## License

MIT License - see [LICENSE](LICENSE) for details.
