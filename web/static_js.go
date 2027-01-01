package web

import "embed"

// static is empty in the WebAssembly build: the page's files are served next
// to the .wasm, so embedding them too would only make the download bigger.
var static embed.FS
