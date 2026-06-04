package web

import "embed"

// Assets contains the static HTML, CSS, and JS files for the dashboard UI.
//go:embed index.html static/*
var Assets embed.FS
