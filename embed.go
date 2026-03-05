package main

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var embeddedContent embed.FS

func init() {
	embeddedFS = fs.FS(embeddedContent)
}
