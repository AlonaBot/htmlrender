// Package card 提供集成测试共用的 HTML、字体、样式与图片。
package card

import "embed"

// HTML 包含待渲染的静态资料卡。
//
//go:embed card.html
var HTML string

// Files 保留素材的相对目录，供 htmlrender.AssetsFromFS 读取。
//
//go:embed styles fonts images
var Files embed.FS
