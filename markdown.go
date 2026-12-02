package htmlrender

import (
	"bytes"
	"fmt"

	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
)

const markdownCSS = `
html { background: #f5f4f0; color: #202b29; }
body { margin: 0; padding: 40px; font: 17px/1.75 -apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif; }
h1,h2,h3 { line-height: 1.3; color: #123b34; }
h1 { font-size: 34px; border-bottom: 3px solid #c8a55b; padding-bottom: 20px; }
h2 { font-size: 25px; margin-top: 32px; }
pre { background: #163a33; color: #eaf2e9; padding: 22px; border-radius: 12px; white-space: pre-wrap; overflow-wrap: anywhere; }
code { font-family: Menlo, monospace; font-size: 14px; }
blockquote { margin: 20px 0; border-left: 4px solid #b89a56; padding: 4px 20px; background: #e9e8df; }
table { border-collapse: collapse; width: 100%; margin: 24px 0; }
th,td { border: 1px solid #cbd4cb; padding: 10px 14px; text-align: left; }
th { background: #e3e9df; } img { max-width: 100%; } a { color: #236e5e; }
`

// MarkdownToHTML 生成两种引擎共用的静态文档，允许调用方提供内嵌 HTML。
func MarkdownToHTML(source string) (string, error) {
	parser := parser.New(parser.WithExtensions(extension.NewGFMParser()))
	renderer := html.New(html.WithUnsafe(), html.WithExtensions(extension.NewGFMHTMLRenderer()))
	var body bytes.Buffer
	input := []byte(source)
	if err := renderer.Render(&body, input, parser.Parse(input)); err != nil {
		return "", fmt.Errorf("markdown: %w", err)
	}
	return "<!doctype html><html><head><meta charset=\"utf-8\"><style>" + markdownCSS + "</style></head><body>" + body.String() + "</body></html>", nil
}
