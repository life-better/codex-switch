package main

import (
	"fmt"
	"os"

	"github.com/sclihuiming/codex-switch/internal/cli"
)

func main() {
	if err := cli.New(os.Stdin, os.Stdout, os.Stderr).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(cli.ExitCode(err))
	}
}
