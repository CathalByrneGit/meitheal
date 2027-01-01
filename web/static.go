//go:build !js

package web

import "embed"

//go:embed static
var static embed.FS
