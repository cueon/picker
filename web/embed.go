// Package web embeds the static export of the UI (web/out) into the binary.
package web

import "embed"

// Out holds the files produced by `pnpm build` in this directory.
//
//go:embed all:out
var Out embed.FS
