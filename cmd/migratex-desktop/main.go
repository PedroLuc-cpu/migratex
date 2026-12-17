//go:build windows || (linux && desktop)

package main

import (
	"embed"
	"github.com/pedroluc-cpu/migratex/internal/desktop"
	"io/fs"
	"log"
)

//go:embed all:assets
var recursos embed.FS

func main() {
	arquivos, erro := fs.Sub(recursos, "assets/dist")
	if erro != nil {
		log.Fatal(erro)
	}
	if erro = desktop.Executar(arquivos); erro != nil {
		log.Fatal(erro)
	}
}
