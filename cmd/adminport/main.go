package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/teamyuuga/AdminPort/internal/database"
	"github.com/teamyuuga/AdminPort/internal/server"
	"github.com/teamyuuga/AdminPort/migrations"
	"golang.org/x/term"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	var cancelRestore func() bool
	// A terminal read may remain blocked after Ctrl+C. Restore echo before
	// exiting even if the interrupt arrived during a hidden password prompt.
	if len(os.Args) == 2 && os.Args[1] == "init" {
		fd := int(os.Stdin.Fd())
		if state, err := term.GetState(fd); err == nil {
			cancelRestore = context.AfterFunc(ctx, func() {
				_ = term.Restore(fd, state)
				os.Exit(130)
			})
		}
	}
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	if cancelRestore != nil {
		cancelRestore()
	}
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 1 && args[0] == "serve" {
		if err := server.Serve(ctx, os.Getenv("ADMINPORT_LISTEN")); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	if len(args) == 1 && args[0] == "init" {
		if err := initialize(ctx, os.Stdin, errOut); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintln(out, "administrator created")
		return 0
	}
	if len(args) != 1 || args[0] != "migrate" {
		fmt.Fprintln(errOut, "usage: adminport migrate | init | serve")
		return 2
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	applied, err := database.Migrate(ctx, os.Getenv("ADMINPORT_DATABASE_URL"), migrations.SQL)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "migrations applied: %d\n", applied)
	return 0
}
