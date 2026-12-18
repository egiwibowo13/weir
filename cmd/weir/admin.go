package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

const adminUsage = "usage: weir admin create --email <email> --name <name> | weir admin reset --email <email>"

// admin manages accounts directly in the database, for example when nobody can
// sign in. It only needs WEIR_DATABASE_URL.
func admin(args []string, env config.LookupFunc, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "create" && args[0] != "reset") {
		fmt.Fprintln(stderr, adminUsage)
		return 2
	}
	action := args[0]
	flags := flag.NewFlagSet("admin "+action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	email := flags.String("email", "", "admin email")
	var name *string
	if action == "create" {
		name = flags.String("name", "", "admin name")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *email == "" || (name != nil && *name == "") {
		fmt.Fprintln(stderr, adminUsage)
		return 2
	}
	url, _ := env("WEIR_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(stderr, "WEIR_DATABASE_URL: is required")
		return 1
	}

	password, err := readPassword(stdin, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx := context.Background()
	database, err := db.Open(ctx, url)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer database.Close()
	trail := audit.New(audit.Deps{DB: database, Logger: telemetry.NewLogger(stderr, "warn")})
	defer trail.Flush(ctx) // before the database closes
	service := identity.New(identity.Deps{DB: database, Audit: trail.Writer()}).Service()

	if action == "create" {
		_, err = service.CreateAdmin(ctx, identity.NewAdmin{Email: *email, Name: *name, Password: password})
	} else {
		err = service.ResetPassword(ctx, *email, password)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if action == "create" {
		fmt.Fprintln(stdout, "Admin created")
	} else {
		fmt.Fprintln(stdout, "Password changed")
	}
	return 0
}

// readPassword hides typing on a terminal and otherwise reads one line, so the
// password never appears in the arguments or the shell history.
func readPassword(stdin io.Reader, prompt io.Writer) (string, error) {
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		fmt.Fprint(prompt, "Password: ")
		password, err := term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(prompt)
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		return string(password), nil
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}
