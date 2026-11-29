// Package profilecard 为集成测试提供直连渲染服务并回复资料卡的插件。
package profilecard

import (
	"html"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	card "github.com/AlonaBot/htmlrender/tests/testdata/card"
)

// New 注册 /profile [name]，素材随请求传递，生成结果经通用媒体接口发送。
func New() *sdk.Plugin {
	p := sdk.NewPlugin()
	p.Command("profile").Description("Render a profile card").Menu().Args("name").Optional("name", "林间来信").RawTail().Handle(func(c *sdk.Context, name string) error {
		// 1. 从业务插件自己的配置创建客户端；客户端及素材归本次调用持有。
		values := c.Config()
		connection, err := client.New(client.Config{Endpoint: values.String("endpoint"), Token: values.String("token")})
		if err != nil {
			return err
		}
		defer connection.Close()
		assets, err := htmlrender.AssetsFromFS(card.Files)
		if err != nil {
			return err
		}
		markup := strings.Replace(card.HTML, "林间来信", html.EscapeString(name), 1)
		result, err := connection.Render(c, htmlrender.Request{
			HTML: markup, Assets: assets, Engine: c.Config().String("engine"),
			Options: htmlrender.Options{Width: 800, Selector: "#card", OmitBackground: true},
		})
		if err != nil {
			return err
		}
		// 2. Image 按图片实际大小选择内联或上传，再由当前会话发送。
		image, err := media.Image(c, result.Data)
		if err != nil {
			return err
		}
		_, err = c.Send(image)
		return err
	})
	return p
}
