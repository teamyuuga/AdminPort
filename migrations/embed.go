// Package migrations holds the schema shipped with this executable.
package migrations

import "embed"

// SQL includes only versioned migrations at the root of this package.
//
//go:embed [0-9]*.sql
var SQL embed.FS
