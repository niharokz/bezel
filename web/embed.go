// Package web holds the page, its styles and scripts. They are built into
// the Bezel binary, so a release is a single file.
package web

import "embed"

//go:embed templates static
var FS embed.FS
