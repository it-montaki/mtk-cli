package setup

import (
	"os"
	"strings"
	"testing"
)

func TestReadmeKeepsThePrompt(t *testing.T) {
	body, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, needle := range []string{
		"curl -fsSL https://github.com/it-montaki/mtk-cli/releases/latest/download/install.sh | sh",
		`export PATH="$HOME/.mtk/node/bin:$HOME/.mtk/bin:$PATH"`,
		`$env:Path = "$env:USERPROFILE\.mtk\node;$env:USERPROFILE\.mtk\bin;" + $env:Path`,
		"mtk setup",
		"irm https://github.com/it-montaki/mtk-cli/releases/latest/download/install.ps1 | iex",
		"Não clone repositórios, não instale Node e não edite .env por conta própria.",
		"Se o comando disser que falta o Docker",
		"Windows containers",
		"mtk fake up",
		"curl -fsS http://localhost:3000/health",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("README is missing %s", needle)
		}
	}
}
