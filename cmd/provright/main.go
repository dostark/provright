// Command provright runs the reference formal-layer gate.
package main

import (
	"io"
	"os"

	"github.com/dostark/provright/internal/gate"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return gate.Run(args, stdout, stderr)
}
