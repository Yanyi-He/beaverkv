// Package visualizer embeds the read-only operations page. It needs no frontend
// build, remote assets, persistent credentials, or destructive control endpoint.
package visualizer

import "embed"

//go:embed index.html styles.css app.js
var Files embed.FS
