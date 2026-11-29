// Package card 提供资料卡示例共用的 HTML、字体、样式与图片。
package card

import "embed"

// HTML 包含待渲染的静态资料卡。
//
//go:embed card.html
var HTML string

// Files 保留素材的相对目录，供 t2i.AssetsFromFS 读取。
//
//go:embed styles fonts images
var Files embed.FS
