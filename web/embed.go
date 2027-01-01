// Package web holds the static, public surface of the application.
package web

import "embed"

//go:embed index.html login.html theme.js site.css account.js signin.html devices.html tracker.js ui
var Public embed.FS
