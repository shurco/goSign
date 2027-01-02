package main

import (
	"fmt"
	"os"

	"github.com/shurco/firmisto/internal/server"
	"github.com/shurco/firmisto/internal/worker"
)

var (
	version   = "v0.0.1"
	gitCommit = "00000000"
	buildDate = "14.12.2023"
)

const usage = `usage: firmisto <command>
  server                  the web app and the API (the default)
  worker                  the job queue and the scheduled tasks
  migrate [status]        apply the database migrations, or list them
  make-admin <email>      make a user an administrator of the server
  reset-2fa <email>       turn two-factor authentication off for a user
  unlink-oidc <email>|--all
                          remove the link to the sign-in provider
  version`

func main() {
	command, args := "server", []string(nil)
	if len(os.Args) > 1 {
		command, args = os.Args[1], os.Args[2:]
	}

	switch command {
	case "version", "-v", "--version":
		fmt.Printf("firmisto %s (%s) from %s\n", version, gitCommit, buildDate)
	case "server":
		server.Version = version
		serve(server.Run)
	case "worker":
		serve(worker.Run)
	case "migrate":
		migrate(args)
	case "make-admin":
		runForUser(command, args, server.MakeAdmin, "is now an admin. If the web app is open, reload the page")
	case "reset-2fa":
		runForUser(command, args, server.ResetTwoFactor, "signs in with the password only now. All sessions of the user have ended")
	case "unlink-oidc":
		unlinkOIDC(args)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

// serve runs the server or the worker. Both log their errors themselves.
func serve(run func() error) {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

// migrate runs `migrate [up|status]`.
func migrate(args []string) {
	command := "up"
	if len(args) > 0 {
		command = args[0]
	}
	if err := server.Migrate(command); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

// unlinkOIDC runs `unlink-oidc <email>|--all`, like runForUser.
func unlinkOIDC(args []string) {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: firmisto unlink-oidc <email>|--all")
		os.Exit(2)
	}
	unlinked, err := server.UnlinkOIDC(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "unlink-oidc: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Accounts unlinked from the sign-in provider: %d. Their sessions have ended\n", unlinked)
}

// runForUser runs `<command> <email>`: exit code 2 on wrong usage, 1 on failure.
func runForUser(command string, args []string, run func(email string) error, done string) {
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "usage: firmisto %s <email>\n", command)
		os.Exit(2)
	}
	if err := run(args[0]); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", command, err)
		os.Exit(1)
	}
	fmt.Printf("%s %s\n", args[0], done)
}
