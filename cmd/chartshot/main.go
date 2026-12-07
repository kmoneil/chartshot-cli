// Command chartshot is the command line for charts.littleguy.dev: a chart
// described in JSON in, a PNG or SVG out.
//
// This file only joins the process to internal/cli, which holds every command.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kmoneil/chartshot-cli/internal/cli"
)

func main() {
	// An interrupt cancels the request in flight, so a command stops between
	// steps and never part way through writing a file. After the first, the
	// signals are the system's again: a second stops chartshot where it
	// stands, should a step not end on the first (t94).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	code := cli.Main(ctx, os.Args[1:], cli.Env{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getenv: os.Getenv,
	})
	stop()
	os.Exit(code)
}
