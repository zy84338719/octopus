package public

import "embed"

//go:embed assets index.html
var StaticFS embed.FS
