package main

import (
	"context"
	"fmt"
	"os"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/client"
	card "github.com/AlonaBot/htmlrender/demo/fixtures/bundled"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	endpoint := "http://127.0.0.1:8999"
	if len(os.Args) > 1 {
		endpoint = os.Args[1]
	}
	c, err := client.New(client.Config{Endpoint: endpoint, Token: os.Getenv("HTMLRENDER_TOKEN")})
	if err != nil {
		return err
	}
	defer c.Close()
	assets, err := t2i.AssetsFromFS(card.Files)
	if err != nil {
		return err
	}
	result, err := c.Render(context.Background(), t2i.Request{HTML: card.HTML, Assets: assets, Engine: t2i.Chromium,
		Options: t2i.Options{Width: 800, Selector: "#card", OmitBackground: true}})
	if err != nil {
		return err
	}
	return os.WriteFile("http.png", result.Data, 0644)
}
