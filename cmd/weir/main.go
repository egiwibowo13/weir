// Command weir runs the Weir AI gateway.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/server"
)

// version is set at build time with -ldflags.
var version = "dev"

const usage = "usage: weir <serve|migrate|admin|verify-audit|version>"

func main() {
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, env config.LookupFunc, stdin io.Reader, stdout, stderr io.Writer) int {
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
	case "migrate":
		return migrate(args[1:], env, stdout, stderr)
	case "admin":
		return admin(args[1:], env, stdin, stdout, stderr)
	case "verify-audit":
		return verifyAudit(args[1:], env, stdout, stderr)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}

func serve(args []string, env config.LookupFunc, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	checkConfig := flags.Bool("check-config", false, "validate the configuration and exit")
	mode := flags.String("mode", "", `"privacy" serves the standalone privacy API without the chat data plane`)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *mode != "" && *mode != "privacy" {
		fmt.Fprintln(stderr, `weir serve: --mode must be "privacy"`)
		return 2
	}
	cfg, err := config.Load(env)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *checkConfig {
		fmt.Fprintln(stdout, "Config OK")
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, cfg, stderr, server.Options{PrivacyOnly: *mode == "privacy"}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// migrate only needs the database, so it does not load the full configuration.
func migrate(args []string, env config.LookupFunc, stdout, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "up" && args[0] != "status") {
		fmt.Fprintln(stderr, "usage: weir migrate <up|status>")
		return 2
	}
	url, _ := env("WEIR_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(stderr, "WEIR_DATABASE_URL: is required")
		return 1
	}
	if err := runMigrate(context.Background(), args[0], url, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func runMigrate(ctx context.Context, action, url string, stdout io.Writer) error {
	database, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer database.Close()

	if action == "up" {
		applied, err := database.MigrateUp(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Applied %d migration(s)\n", applied)
		return nil
	}
	statuses, err := database.MigrationStatus(ctx)
	if err != nil {
		return err
	}
	for _, s := range statuses {
		state := "pending"
		if s.Applied {
			state = "applied"
		}
		fmt.Fprintf(stdout, "%-8s %s\n", state, s.Name)
	}
	return nil
}

// verifyAudit checks the hash chain of the audit trail. It only needs
// WEIR_DATABASE_URL. It exits with 1 when the chain is broken.
func verifyAudit(args []string, env config.LookupFunc, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: weir verify-audit")
		return 2
	}
	url, _ := env("WEIR_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(stderr, "WEIR_DATABASE_URL: is required")
		return 1
	}
	ctx := context.Background()
	database, err := db.Open(ctx, url)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer database.Close()
	result, err := audit.New(audit.Deps{DB: database}).Service().Verify(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !result.OK {
		fmt.Fprintf(stdout, "Audit chain broken at event %d (%d events verified before it)\n", *result.FirstBadSeq, result.Checked)
		return 1
	}
	fmt.Fprintf(stdout, "Audit chain OK (%d events)\n", result.Checked)
	return 0
}
