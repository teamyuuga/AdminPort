package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCommandErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		url  string
		code int
		want string
	}{
		{"missing command", nil, "", 2, "usage"},
		{"unknown command", []string{"secret"}, "", 2, "usage"},
		{"no rollback", []string{"migrate", "down"}, "", 2, "usage"},
		{"no password arguments", []string{"init", "secret"}, "", 2, "usage"},
		{"missing URL", []string{"migrate"}, "  ", 1, "required"},
		{"malformed", []string{"migrate"}, "postgres://user:secret@host:bad/db", 1, "invalid"},
		{"implicit database", []string{"migrate"}, "postgres://user:secret@host", 1, "invalid"},
		{"bad config", []string{"migrate"}, "postgres://user:secret@host/db?sslmode=invalid", 1, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ADMINPORT_DATABASE_URL", tc.url)
			var out, stderr bytes.Buffer
			code := run(t.Context(), tc.args, &out, &stderr)
			if code != tc.code || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) ||
				strings.Contains(stderr.String(), "secret") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestValidEmail(t *testing.T) {
	for _, value := range []string{"", "user", "no host@", "a@b.invalid, c@d.invalid",
		"Display <a@b.invalid>", "x\n@example.invalid", strings.Repeat("x", 250) + "@example.invalid"} {
		if validEmail(value) {
			t.Errorf("accepted invalid email %q", value)
		}
	}
	if !validEmail("operator+setup@example.invalid") {
		t.Fatal("rejected valid email")
	}
}
