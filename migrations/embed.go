package migrations

import "embed"

// Files ships migration SQL with the command, independent of working directory.
//
//go:embed *.sql
var Files embed.FS
