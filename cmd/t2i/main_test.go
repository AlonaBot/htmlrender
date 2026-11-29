package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

// 环境凭据参与实际请求，但不能出现在 Go FlagSet 的默认值帮助文本中。
func TestTokenHelp(t *testing.T) {
	t.Setenv("HTMLRENDER_TOKEN", "do-not-print-this-token")
	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	var help bytes.Buffer
	flags.SetOutput(&help)
	config := settings(flags)
	flags.PrintDefaults()
	if strings.Contains(help.String(), config.Token) {
		t.Fatal("help text exposes the environment token")
	}
	if config.Token != "do-not-print-this-token" {
		t.Fatal("environment token was not retained")
	}
	if err := flags.Parse([]string{"--token", ""}); err != nil || config.Token != "" {
		t.Fatalf("explicit empty token: error=%v", err)
	}
}
