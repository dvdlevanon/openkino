// Command openkino is the single openkino binary: admin CLI and server.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/dvdlevanon/openkino/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, &cli.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getwd:  os.Getwd,
	}, os.Args[1:])
	stop()
	os.Exit(code)
}
