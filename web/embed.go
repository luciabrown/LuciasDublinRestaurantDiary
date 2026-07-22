// Package web embeds the static frontend (HTML/CSS/JS) so it ships inside
// the compiled server binary — no separate static file deployment needed.
package web

import "embed"

//go:embed index.html static
var FS embed.FS
