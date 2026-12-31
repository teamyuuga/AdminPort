package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/teamyuuga/AdminPort/internal/database"
	"github.com/teamyuuga/AdminPort/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 1 && args[0] == "init" {
		if err := initialize(ctx, os.Stdin, errOut); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintln(out, "administrator created")
		return 0
	}
	if len(args) != 1 || args[0] != "migrate" {
		fmt.Fprintln(errOut, "usage: adminport migrate | init")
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
