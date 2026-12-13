// Command weir runs the Weir AI gateway.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/weirhq/weir/internal/platform/config"
)

// version is set at build time with -ldflags.
var version = "dev"

const usage = "usage: weir <serve|migrate|admin|verify-audit|version>"

func main() {
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

func run(args []string, env config.LookupFunc, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, "weir", version)
		return 0
	case "serve":
		return serve(args[1:], env, stdout, stderr)
	case "migrate", "admin", "verify-audit":
		fmt.Fprintf(stderr, "weir %s: not implemented yet\n", args[0])
		return 1
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}

func serve(args []string, env config.LookupFunc, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	checkConfig := flags.Bool("check-config", false, "validate the configuration and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if _, err := config.Load(env); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *checkConfig {
		fmt.Fprintln(stdout, "Config OK")
		return 0
	}
	fmt.Fprintln(stderr, "weir serve: not implemented yet")
	return 1
}
