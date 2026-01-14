package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:   "completion [shell]",
	Short: "Generate shell completion scripts",
	Long: `Generate shell completion scripts for worktree.

Available shells: bash, zsh, fish, powershell

To load completions:

Bash:
  # Linux
  $ worktree completion bash > /etc/bash_completion.d/worktree

  # macOS (with Homebrew)
  $ worktree completion bash > $(brew --prefix)/etc/bash_completion.d/worktree

Zsh:
  # If shell completion is not already enabled in your environment,
  # you will need to enable it. Add this to your ~/.zshrc:
  autoload -Uz compinit && compinit

  # To load completions for each session, execute once:
  $ worktree completion zsh > "${fpath[1]}/_worktree"

  # Or on macOS with Homebrew:
  $ worktree completion zsh > $(brew --prefix)/share/zsh/site-functions/_worktree

Fish:
  $ worktree completion fish > ~/.config/fish/completions/worktree.fish

PowerShell:
  PS> worktree completion powershell | Out-String | Invoke-Expression

  # To load completions for every new session, run:
  PS> worktree completion powershell > worktree.ps1
  # and source this file from your PowerShell profile.

Shell Integration (optional):
  Add this function to switch directories with completion:

  # Bash/Zsh
  wt() { cd "$(worktree switch --print-path "$@")" }
`,
	DisableFlagsInUseLine: true,
	ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
	Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
	RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "bash":
			return cmd.Root().GenBashCompletion(os.Stdout)
		case "zsh":
			return cmd.Root().GenZshCompletion(os.Stdout)
		case "fish":
			return cmd.Root().GenFishCompletion(os.Stdout, true)
		case "powershell":
			return cmd.Root().GenPowerShellCompletionWithDesc(os.Stdout)
		default:
			return fmt.Errorf("unknown shell: %s", args[0])
		}
	},
}

func init() {
	rootCmd.AddCommand(completionCmd)
}
