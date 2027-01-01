package main

import (
	"fmt"
	"os"

	"github.com/shurco/gosign/internal/server"
)

var (
	version   = "v0.0.1"
	gitCommit = "00000000"
	buildDate = "14.12.2023"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "-v", "--version":
			fmt.Printf("gosign-server %s (%s) from %s\n", version, gitCommit, buildDate)
			return
		case "make-admin":
			runForUser("make-admin", os.Args[2:], server.MakeAdmin, "is now an admin. If the web app is open, reload the page")
			return
		case "reset-2fa":
			runForUser("reset-2fa", os.Args[2:], server.ResetTwoFactor, "signs in with the password only now. All sessions of the user have ended")
			return
		}
	}

	if err := server.Run(); err != nil {
		os.Exit(1)
	}
}

// runForUser runs `<command> <email>`: exit code 2 on wrong usage, 1 on failure.
func runForUser(command string, args []string, run func(email string) error, done string) {
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "usage: gosign-server %s <email>\n", command)
		os.Exit(2)
	}
	if err := run(args[0]); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", command, err)
		os.Exit(1)
	}
	fmt.Printf("%s %s\n", args[0], done)
}
