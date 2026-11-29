// Package alonabot 为插件提供共享连接配置和直连渲染客户端。
package alonabot

import (
	"context"

	"github.com/AlonaBot/AlonaBot/sdk/service"
	"github.com/AlonaBot/htmlrender/sdk/client"
)

// ConnectionRequest 请求当前渲染服务的连接配置。
type ConnectionRequest struct{}

// Connection 携带服务地址和凭据；调用方应按 secret 处理 Token。
type Connection struct {
	Endpoint string `json:"endpoint"`
	Token    string `json:"token"`
}

// ConnectionService 声明 htmlrender 插件提供的共享连接信息。
var ConnectionService = service.JSON[ConnectionRequest, Connection]("htmlrender/connection")

// Connect 读取连接配置快照，返回由调用方持有和关闭的 HTTP 客户端。
// 配置变化后重新调用 Connect，已创建的客户端继续使用原快照。
func Connect(ctx context.Context) (*client.Client, error) {
	connection, err := ConnectionService.Call(ctx, ConnectionRequest{})
	if err != nil {
		return nil, err
	}
	return client.New(client.Config{Endpoint: connection.Endpoint, Token: connection.Token})
}
