package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/teamyuuga/AdminPort/internal/auth"
	"github.com/teamyuuga/AdminPort/internal/database"
	"github.com/teamyuuga/AdminPort/internal/database/generated"
	"golang.org/x/term"
)

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && len(email) <= 254 &&
		!strings.ContainsAny(email, "\r\n\t ")
}

func initialize(ctx context.Context, in *os.File, prompts io.Writer) error {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("init requires an interactive terminal")
	}
	fmt.Fprint(prompts, "Administrator email: ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return errors.New("could not read email")
	}
	email := strings.TrimSpace(line)
	if !validEmail(email) {
		return errors.New("enter one valid email address")
	}
	hash, err := readNewPassword(fd, prompts)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, os.Getenv("ADMINPORT_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := queries.New(db).CreateAdministrator(ctx, queries.CreateAdministratorParams{
		Email: email, PasswordHash: hash,
	})
	if err != nil {
		return errors.New("administrator setup failed: check migrations and database permissions")
	}
	if rows != 1 {
		return errors.New("an administrator already exists")
	}
	return nil
}

func readNewPassword(fd int, prompts io.Writer) (string, error) {
	read := func(prompt string) ([]byte, error) {
		fmt.Fprint(prompts, prompt)
		value, err := term.ReadPassword(fd)
		fmt.Fprintln(prompts)
		if err != nil {
			return nil, errors.New("could not read password")
		}
		return value, nil
	}
	password, err := read("Password: ")
	if err != nil {
		return "", err
	}
	defer clear(password)
	confirm, err := read("Confirm password: ")
	if err != nil {
		return "", err
	}
	defer clear(confirm)
	if !bytes.Equal(password, confirm) {
		return "", errors.New("passwords do not match")
	}
	return auth.HashPassword(password)
}
