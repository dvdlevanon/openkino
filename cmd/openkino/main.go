// Command openkino is the single openkino binary: admin CLI and server.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/dvdlevanon/openkino/internal/api"
	"github.com/dvdlevanon/openkino/internal/cli"
	"github.com/dvdlevanon/openkino/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, &cli.IO{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Getwd:       os.Getwd,
		Interactive: interactive(),
	}, os.Args[1:], api.Command(web.Dist()))
	interrupted := ctx.Err() != nil
	stop()
	if interrupted {
		code = 130 // stopped by Ctrl-C (or SIGTERM), as shells expect
	}
	os.Exit(code)
}

// interactive: stdin is a terminal, or OPENKINO_INTERACTIVE=1 says to ask
// anyway (scripts and tests that answer on stdin).
func interactive() bool {
	switch os.Getenv("OPENKINO_INTERACTIVE") {
	case "1":
		return true
	case "0":
		return false
	}
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
