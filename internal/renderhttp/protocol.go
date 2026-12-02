// Package renderhttp 定义客户端、HTTP 服务和本机控制共同使用的渲染协议路径与元数据头。
package renderhttp

const (
	// RenderPath 接收共享渲染请求并返回图片正文。
	RenderPath = "/v1/render"
	// HealthPath 返回服务及引擎状态。
	HealthPath = "/healthz"
	// AstrBotPath 标识 AstrBot 兼容接口的路径前缀。
	AstrBotPath = "/text2img"
	// GeneratePath 接收 AstrBot 图片生成请求。
	GeneratePath = AstrBotPath + "/generate"
	// ImagePath 指向持久化图片，后接图片 ID。
	ImagePath = AstrBotPath + "/data/"
	// ImageWidthHeader 返回图片的物理像素宽度。
	ImageWidthHeader = "X-Image-Width"
	// ImageHeightHeader 返回图片的物理像素高度。
	ImageHeightHeader = "X-Image-Height"
	// EngineHeader 返回实际使用的渲染引擎。
	EngineHeader = "X-Render-Engine"
	// DurationHeader 返回服务测得的渲染耗时。
	DurationHeader = "X-Render-Duration"
)
