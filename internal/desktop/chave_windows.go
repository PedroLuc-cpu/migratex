package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func proteger(dados []byte, cifrar bool) ([]byte, error) {
	if len(dados) == 0 {
		return nil, errors.New("arquivo de chave vazio")
	}
	entrada := windows.DataBlob{Size: uint32(len(dados)), Data: &dados[0]}
	var saida windows.DataBlob
	var erro error
	if cifrar {
		erro = windows.CryptProtectData(&entrada, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &saida)
	} else {
		erro = windows.CryptUnprotectData(&entrada, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &saida)
	}
	if erro != nil {
		return nil, errors.New("o Windows não abriu a chave deste usuário")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(saida.Data)))
	return append([]byte(nil), unsafe.Slice(saida.Data, saida.Size)...), nil
}
func chave(pasta string) (string, error) {
	arquivo := filepath.Join(pasta, "chave.dpapi")
	dados, erro := os.ReadFile(arquivo)
	if os.IsNotExist(erro) {
		if _, e := os.Stat(filepath.Join(pasta, "console.db")); !os.IsNotExist(e) {
			return "", errors.New("chave ausente. Recupere chave.dpapi para este usuário")
		}
		segredo := make([]byte, 32)
		rand.Read(segredo)
		dados, erro = proteger(segredo, true)
		if erro == nil {
			erro = novoArquivo(arquivo, dados)
		}
	}
	if erro != nil {
		return "", erro
	}
	valor, erro := proteger(dados, false)
	return hex.EncodeToString(valor), erro
}
func diretorio() (string, error) {
	p := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(p) {
		return "", errors.New("LocalAppData indisponível")
	}
	return filepath.Join(p, "MigrateX"), nil
}
func abrirPasta(pasta string) error {
	nome, erro := windows.UTF16PtrFromString(pasta)
	if erro != nil {
		return erro
	}
	return windows.ShellExecute(0, nil, nome, nil, nil, windows.SW_SHOWNORMAL)
}
