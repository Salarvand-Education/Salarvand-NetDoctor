package main

import (
	"context"
	"os"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/cli"
)

func main() {
	os.Exit(cli.Execute(context.Background(), cli.Options{
		Args:   os.Args[1:],
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}
