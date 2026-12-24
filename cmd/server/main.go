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
			makeAdmin(os.Args[2:])
			return
		}
	}

	if err := server.Run(); err != nil {
		os.Exit(1)
	}
}

// makeAdmin runs `make-admin <email>`: exit code 2 on wrong usage, 1 on failure.
func makeAdmin(args []string) {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: gosign-server make-admin <email>")
		os.Exit(2)
	}
	if err := server.MakeAdmin(args[0]); err != nil {
		fmt.Fprintf(os.Stderr, "make-admin: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s is now an admin. If the web app is open, reload the page\n", args[0])
}
