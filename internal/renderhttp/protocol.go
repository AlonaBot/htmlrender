// Package renderhttp 定义客户端、HTTP 服务和本机控制共同使用的渲染协议路径与元数据头。
package renderhttp

import "github.com/AlonaBot/htmlrender"

const (
	// RenderPath 接收共享渲染请求并返回图片正文。
	RenderPath = "/v1/render"
	// HealthPath 返回服务及引擎状态。
	HealthPath = "/healthz"
	// WidthHeader 返回图片的物理像素宽度。
	WidthHeader = "X-Render-Width"
	// HeightHeader 返回图片的物理像素高度。
	HeightHeader = "X-Render-Height"
	// EngineHeader 返回实际使用的渲染引擎。
	EngineHeader = "X-Render-Engine"
	// DurationHeader 返回服务测得的渲染耗时。
	DurationHeader = "X-Render-Duration"
)

// Capabilities 返回健康检查公布的能力；登记 Chromium 时支持受限渲染。
func Capabilities(engines map[htmlrender.EngineName]htmlrender.EngineStatus) []string {
	if _, ok := engines[htmlrender.Chromium]; ok {
		return []string{"restricted"}
	}
	return []string{}
}
