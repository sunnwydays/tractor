// Package web embeds the browser app.
package web

import "embed"

//go:embed *.html *.css *.js data
var Files embed.FS
