package main

import (
	"os"

	"github.com/AldenWangExis/yx-cli/internal/cli"
)

func main() {
	cmd := cli.NewRootCommand()
	// cobra already writes "Error: <err>" to stderr; printing it here again doubled every error.
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
