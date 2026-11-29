# 渲染能力速览

一套输入协议，通过 `engine` 选择适合的渲染路径。

| 调用入口 | 典型用途 | 生命周期 |
| --- | --- | --- |
| Go SDK | 宿主内共享 Renderer | 宿主管理 |
| CLI | 本地快速生成图片 | 复用守护进程 |
| HTTP | 多个插件共同调用 | 服务长期驻留 |

## 一次渲染

```go
result, err := renderer.Render(ctx, t2i.Request{
    HTML:   "<h1>你好，世界</h1>",
    Engine: t2i.Blitz,
})
if err != nil {
    return err
}
```

> 插件共享同一 endpoint。一次调用完成后，浏览器和渲染服务继续保留。

- **PNG**：适合文字、卡片和透明素材
- **JPEG**：支持质量配置，适合图片内容
- **整页输出**：保留文章末尾，超过引擎尺寸能力时明确报错
