package main

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/teamyuuga/AdminPort/internal/database"
	"github.com/teamyuuga/AdminPort/internal/database/generated"
	"golang.org/x/term"
)

// operatorRecovery is reachable only via the CLI. The operator connection
// must be provided separately from the web service environment.
func operatorRecovery(ctx context.Context, command string, in *os.File, prompts io.Writer) error {
	dsn := os.Getenv("ADMINPORT_OPERATOR_DATABASE_URL")
	if dsn == "" {
		return errors.New("ADMINPORT_OPERATOR_DATABASE_URL is required")
	}
	var hash string
	if command == "reset-password" {
		fd := int(in.Fd())
		if !term.IsTerminal(fd) {
			return errors.New("password reset requires an interactive terminal")
		}
		var err error
		hash, err = readNewPassword(fd, prompts)
		if err != nil {
			return err
		}
	}
	failed := errors.New("operator recovery failed: check database access and administrator setup")
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		return failed
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return failed
	}
	defer tx.Rollback()
	q := queries.New(tx)
	if _, err := q.LockAccount(ctx); err != nil {
		return failed
	}
	switch command {
	case "reset-password":
		if err := q.ReplacePassword(ctx, hash); err != nil {
			return failed
		}
	case "reset-mfa":
		if err := q.SetFactor(ctx, queries.SetFactorParams{TotpLastStep: -1}); err != nil {
			return failed
		}
		if err := q.ClearCodes(ctx); err != nil {
			return failed
		}
	case "revoke-sessions":
	default:
		return failed
	}
	if err := q.RevokeAll(ctx); err != nil {
		return failed
	}
	if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "operator." + command, Succeeded: true}); err != nil {
		return failed
	}
	if err := tx.Commit(); err != nil {
		return failed
	}
	return nil
}
