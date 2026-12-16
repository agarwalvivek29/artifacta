// Command artifacta is the single binary (CLI + server) for the here.now artifact
// host. Subcommands: login, publish, ls, serve. See services/artifacta-api/AGENTS.md.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		var code cli.ExitCode
		if errors.As(err, &code) { // an expected outcome, already reported
			os.Exit(int(code))
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
