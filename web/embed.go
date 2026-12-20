// Package web 将原生 HTML/CSS/JS 前端打包进单个 Go 可执行文件。
package web

import "embed"

//go:embed index.html assets
var FS embed.FS
