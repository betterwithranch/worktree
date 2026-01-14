package main

import (
	"os"

	"github.com/craigisrael/worktree-cli/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
