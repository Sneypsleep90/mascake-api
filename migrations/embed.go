package migrations

import "embed"

// Files is shared by the migration command and the container image.
//
//go:embed *.sql
var Files embed.FS
