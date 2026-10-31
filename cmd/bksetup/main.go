// Command bksetup sets up the current machine as a Buildkite agent.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"

	"buildkite-setter-upperer/internal/config"
)

const usage = `usage:
  bksetup install --queue <queue> [--tags k=v,...] [--name <name>] [--spawn N] [--agent-version X.Y.Z] [--dry-run]
  bksetup uninstall [--purge]
  bksetup status

The agent token is read from BUILDKITE_AGENT_TOKEN, then from an existing
config, then from stdin.
`

type installOpts struct {
	queue   string
	tags    string
	name    string
	spawn   int
	version string
	dryRun  bool
}

func parseInstall(args []string) (installOpts, error) {
	var o installOpts
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.queue, "queue", "", "queue to register the agent on (required)")
	fs.StringVar(&o.tags, "tags", "", "extra agent tags, comma separated k=v")
	fs.StringVar(&o.name, "name", "%hostname-%spawn", "agent name")
	fs.IntVar(&o.spawn, "spawn", 1, "number of agents to run")
	fs.StringVar(&o.version, "agent-version", "latest", "buildkite-agent version")
	fs.BoolVar(&o.dryRun, "dry-run", false, "print what would change without changing it")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if o.queue == "" {
		return o, errors.New("--queue is required")
	}
	return o, nil
}

// resolveToken picks the token from env, then an existing cfg, then the first line of stdin.
func resolveToken(env string, existingCfg []byte, stdin io.Reader) (string, error) {
	if env != "" {
		return env, nil
	}
	if tok := config.TokenFromConfig(existingCfg); tok != "" {
		return tok, nil
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	if tok := strings.TrimSpace(line); tok != "" {
		return tok, nil
	}
	return "", errors.New("no agent token: set BUILDKITE_AGENT_TOKEN or pipe it on stdin")
}

// tokenInput returns stdin, or a no-echo prompt's answer when stdin is a terminal.
func tokenInput() (io.Reader, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return os.Stdin, nil
	}
	fmt.Fprint(os.Stderr, "Buildkite agent token: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(string(b) + "\n"), nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "install":
		var o installOpts
		if o, err = parseInstall(args); err == nil {
			err = install(ctx, o)
		}
	case "uninstall":
		fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
		purge := fs.Bool("purge", false, "also remove builds, plugins and the buildkite-agent user")
		if err = fs.Parse(args); err == nil {
			err = uninstall(ctx, *purge)
		}
	case "status":
		err = status(ctx)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
