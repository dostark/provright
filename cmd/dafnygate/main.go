// Command dafnygate runs the reference formal-layer gate.
package main

import (
	"os"

	"github.com/dostark/dafnygate/internal/gate"
)

func main() {
	os.Exit(gate.Run(os.Args[1:], os.Stdout, os.Stderr))
}
