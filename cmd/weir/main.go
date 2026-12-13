// Command weir runs the Weir AI gateway.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is set at build time with -ldflags.
var version = "dev"

const usage = "usage: weir <serve|migrate|admin|verify-audit|version>"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, "weir", version)
		return 0
	case "serve", "migrate", "admin", "verify-audit":
		fmt.Fprintf(stderr, "weir %s: not implemented yet\n", args[0])
		return 1
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}
