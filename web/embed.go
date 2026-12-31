package web

import _ "embed"

// IndexHTML embeds the zero-dependency single-file HTML workbench (shared by `llmray ui` and static WASM hosting).
//
//go:embed index.html
var IndexHTML []byte
