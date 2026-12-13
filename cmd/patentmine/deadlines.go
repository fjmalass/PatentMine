package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"patentmine/internal/config"
	"patentmine/internal/domain"
	"patentmine/internal/proto"
	"patentmine/internal/rpc"
)

const deadlinesUsage = `usage:
  patentmine deadlines [options] [patent-number]

List pending deadlines from the daemon (OA responses, US maintenance, EP/national
annuities). Each row includes server-built origin, expiration, and CIP/DIV parentage.

options:
  -json    print JSON (for TUI/scripting)
`

func runDeadlines(args []string) int {
	fs := flag.NewFlagSet("deadlines", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(fs.Output(), deadlinesUsage) }
	var jsonFlag bool
	fs.BoolVar(&jsonFlag, "json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		return 1
	}
	client, err := rpc.Dial(string(cfg.SocketPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "patentmine deadlines: daemon not running (%v)\n", err)
		return 1
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var res proto.DeadlineListResult
	if err := client.Call(ctx, proto.MethodDeadlineList, struct{}{}, &res); err != nil {
		fmt.Fprintf(os.Stderr, "patentmine deadlines: %v\n", err)
		return 1
	}
	if fs.NArg() == 1 {
		want := strings.ToUpper(fs.Arg(0))
		filtered := res.Deadlines[:0]
		for _, d := range res.Deadlines {
			if strings.Contains(strings.ToUpper(d.PatentNumber), want) {
				filtered = append(filtered, d)
			}
		}
		res.Deadlines = filtered
	}

	if jsonFlag {
		return printJSON(res)
	}
	if len(res.Deadlines) == 0 {
		fmt.Println("no pending deadlines")
		return 0
	}
	for _, d := range res.Deadlines {
		due := "—"
		if !d.DueDate.IsZero() {
			due = d.DueDate.Format(domain.DateLayout)
		}
		fmt.Printf("%s  %-16s  %-4s  %s\n", due, d.Kind.Label(), d.Country, d.Title)
		if d.Context != nil && d.Context.Explanation != "" {
			fmt.Printf("  %s\n", d.Context.Explanation)
		}
	}
	return 0
}
