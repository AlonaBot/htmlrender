// Package plugin 提供 htmlrender 共享配置插件。
package plugin

import (
	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/service"
	render "github.com/AlonaBot/htmlrender/sdk/alonabot"
)

// New 登记连接配置 Service，允许已启用插件取得服务地址和凭据。
func New() *sdk.Plugin {
	p := sdk.NewPlugin()
	service.Serve(p, render.ConnectionService).Access(service.AccessPublic).Handle(func(c *sdk.Context, _ render.ConnectionRequest) (render.Connection, error) {
		values := c.Config()
		return render.Connection{Endpoint: values.String("endpoint"), Token: values.String("token")}, nil
	})
	return p
}
