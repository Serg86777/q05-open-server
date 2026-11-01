package miniapp

import "embed"

// Dist is the built mini-app. Vite writes it before the server is compiled.
//
//go:embed all:dist
var Dist embed.FS
