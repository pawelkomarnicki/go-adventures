// Package web embeds the HTML, CSS, and JavaScript for the Go Adventures interface.
package web

import "embed"

// Files contains the browser assets addressed by the application routes.
//
//go:embed *.html *.css *.js
var Files embed.FS
