package web

import "embed"

//go:embed templates/*.html static/css/*.css static/js/*.js
var Files embed.FS
