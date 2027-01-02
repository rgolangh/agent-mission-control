// Command amc is the workflow state daemon and its CLI.
//
//	amc serve  [-listen 127.0.0.1:4200] [-opencode URL]... [-discover]
//	amc list   [-addr URL] [-json]
//	amc mcp    [-addr URL]
//
// `serve` subscribes to each OpenCode server given with -opencode (start
// OpenCode with `opencode --port N`, or `opencode serve --port N`), folds the
// normalized events into per-workflow state, and serves that state over HTTP.
// The OpenCode servers do not need to be running yet; serve keeps retrying.
// `list` asks a running daemon for the current state of every workflow.
// `mcp` serves the same state, plus answer/send, as MCP tools on stdio, so an
// orchestrating agent can drive the workflows (see mcp.go).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/daemon"
)

// commands maps every CLI name, aliases included, to its handler.
var commands = map[string]func([]string) error{
	"serve":     serve,
	"list":      status,
	"status":    status, // alias of list
	"get":       show,
	"show":      show, // alias of get
	"answer":    answer,
	"send":      send,
	"mcp":       mcpServe,
	"install":   installCmd,
	"uninstall": uninstallCmd,
	"doctor":    doctor,
	"judge":     judgeCmd,
	"version":   versionCmd,
	"--version": versionCmd,
	"hook":      func(args []string) error { _ = hook(args); os.Exit(0); return nil }, // a hook must never fail the agent
	"help":      help,
	"-h":        help,
	"--help":    help,
}

func help([]string) error { usage(); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
	}
	if err := cmd(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "amc:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, usageText)
	os.Exit(2)
}

const usageText = `usage:
  amc serve  [-listen 127.0.0.1:4200] [-opencode URL]... [-codex-socket PATH] [-discover] [-completed-idle-after 10h] [-state-file PATH] [-log-text]
  amc list   [-addr URL] [-json]                 list workflows (alias: status)
  amc get    [-addr URL] [-json] <id>            pending asks + history (alias: show)
  amc answer [-addr URL] [-ask ID] <id> <choice> answer a pending ask
  amc send   [-addr URL] <id> <text...>          send free text when no ask is pending
  amc mcp    [-addr URL]                         MCP server on stdio (for agents)
  amc install   [-dry-run] [-only a,b] [-enable] [-force]
                                    binary, user service, agent plugins, desktop UI
  amc uninstall [-dry-run] [-force]             remove what install wrote
  amc doctor                                    check the whole setup
  amc judge [-all] [-only RULES] <transcript.jsonl|file|->
                                    run the done/stuck rules (replay a transcript)
  amc version
<id> is the ID column from list (a unique suffix is enough). <choice> is an
option's number or label; for a permission: once | always | reject.
`

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

func status(args []string) error {
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError) // list, or its alias status
	addr := fs.String("addr", daemon.DefaultAddr(), "daemon address: unix:<socket> (default) or http://host:port (reads the token file)")
	asJSON := fs.Bool("json", false, "print raw JSON instead of a table")
	_ = fs.Parse(args)

	workflows, err := daemon.FetchWorkflows(context.Background(), *addr)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(daemon.WorkflowList{Workflows: workflows})
	}
	if len(workflows) == 0 {
		fmt.Println("no workflows yet")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "STATUS\tTITLE\tWHERE\tID\tUPDATED\tMESSAGE")
	for _, w := range workflows {
		st := string(w.Status)
		if w.Stale {
			st += " (stale)"
		}
		if w.Ended {
			st += " (exited)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", st, orDash(w.Title), tilde(w.Location), shortID(w.SourceID), age(w.UpdatedAt), w.Message)
	}
	return tw.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// tilde shortens a path under $HOME to ~/..., or "-" if unknown.
func tilde(p string) string {
	if p == "" {
		return "-"
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// shortID keeps the distinguishing tail of a long source id.
func shortID(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

func age(t time.Time) string {
	d := time.Since(t).Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}
