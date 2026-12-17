package desktop

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"github.com/pedroluc-cpu/migratex/internal/api"
	"github.com/pedroluc-cpu/migratex/internal/config"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func novoArquivo(nome string, dados []byte) error {
	f, erro := os.OpenFile(nome, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if erro != nil {
		return erro
	}
	_, erro = f.Write(dados)
	if erro == nil {
		erro = f.Sync()
	}
	if erro = errors.Join(erro, f.Close()); erro != nil {
		return errors.Join(erro, os.Remove(nome))
	}
	return nil
}

func prepararProjeto(pasta string) error {
	if erro := os.MkdirAll(pasta, 0700); erro != nil {
		return erro
	}
	arquivo := filepath.Join(pasta, config.NomeArquivo)
	if _, erro := os.Lstat(arquivo); os.IsNotExist(erro) {
		if erro = novoArquivo(arquivo, []byte(config.Modelo)); erro != nil {
			return erro
		}
	}
	cfg, erro := config.CarregarLocal(arquivo)
	if erro != nil {
		return erro
	}
	return os.MkdirAll(cfg.Migracoes.Diretorio, 0700)
}

func abrir(ctx context.Context, pasta string) (*api.Servidor, error) {
	if erro := os.MkdirAll(pasta, 0700); erro != nil {
		return nil, erro
	}
	segredo, erro := chave(pasta)
	if erro != nil {
		return nil, erro
	}
	if erro = restaurarPendente(pasta, segredo); erro != nil {
		return nil, erro
	}
	s, erro := api.Abrir(ctx, pasta, rand.Text()+rand.Text(), "", segredo)
	if erro != nil {
		return nil, erro
	}
	projeto := filepath.Join(pasta, "Projeto")
	if dados, erro := os.ReadFile(filepath.Join(pasta, "projeto.txt")); erro == nil && filepath.IsAbs(string(dados)) {
		if _, erro = config.CarregarLocal(filepath.Join(string(dados), config.NomeArquivo)); erro == nil {
			projeto = string(dados)
		}
	}
	if erro = prepararProjeto(projeto); erro != nil {
		s.Fechar()
		return nil, erro
	}
	s.PastaDesktop = pasta
	s.SelecionarProjeto(projeto)
	return s, nil
}

func cofre(segredo string) (cipher.AEAD, error) {
	bytes, erro := hex.DecodeString(segredo)
	if erro != nil {
		return nil, erro
	}
	bloco, erro := aes.NewCipher(bytes)
	if erro != nil {
		return nil, erro
	}
	return cipher.NewGCMWithRandomNonce(bloco)
}

const formato = "MigrateX Desktop 1"
const limiteBackup = 512 << 20

func lerLimitado(nome string) ([]byte, error) {
	arquivo, erro := os.Open(nome)
	if erro != nil {
		return nil, erro
	}
	defer arquivo.Close()
	dados, erro := io.ReadAll(io.LimitReader(arquivo, limiteBackup+1))
	if erro != nil || len(dados) > limiteBackup {
		return nil, errors.New("cópia ilegível ou maior que 512 MiB")
	}
	return dados, nil
}
func salvarBackup(s *api.Servidor, pasta, destino string) error {
	if !strings.EqualFold(filepath.Ext(destino), ".mxb") {
		return errors.New("use a extensão .mxb")
	}
	temp, erro := os.MkdirTemp(pasta, "snapshot-")
	if erro != nil {
		return erro
	}
	defer os.RemoveAll(temp)
	arquivo := filepath.Join(temp, "base.db")
	if erro = s.Backup(arquivo); erro != nil {
		return erro
	}
	dados, erro := lerLimitado(arquivo)
	if erro != nil {
		return erro
	}
	segredo, erro := chave(pasta)
	if erro != nil {
		return erro
	}
	c, erro := cofre(segredo)
	if erro != nil {
		return erro
	}
	if len(dados)+c.Overhead() > limiteBackup {
		return errors.New("base grande demais para exportação local")
	}
	return novoArquivo(destino, c.Seal(nil, nil, dados, []byte(formato)))
}
func validarBackup(arquivo, segredo string) ([]byte, error) {
	dados, erro := lerLimitado(arquivo)
	if erro != nil {
		return nil, erro
	}
	c, erro := cofre(segredo)
	if erro != nil {
		return nil, erro
	}
	dados, erro = c.Open(nil, nil, dados, []byte(formato))
	if erro != nil {
		return nil, errors.New("backup alterado ou de outra instalação")
	}
	return dados, nil
}
func restaurarPendente(pasta, segredo string) error {
	origem := filepath.Join(pasta, "restaurar.mxb")
	if _, erro := os.Stat(origem); os.IsNotExist(erro) {
		return nil
	}
	dados, erro := validarBackup(origem, segredo)
	if erro != nil {
		return erro
	}
	caminho := filepath.Join(pasta, "restaurada-"+rand.Text()+".db")
	if erro = novoArquivo(caminho, dados); erro != nil {
		return erro
	}
	defer os.Remove(caminho)
	db, erro := sql.Open("sqlite", caminho)
	if erro != nil {
		return erro
	}
	var resultado string
	var versao int
	ok := db.QueryRow("PRAGMA integrity_check").Scan(&resultado) == nil && resultado == "ok" && db.QueryRow("PRAGMA user_version").Scan(&versao) == nil && versao == 1
	if db.Close() != nil || !ok {
		return errors.New("base do backup inválida")
	}
	atual := filepath.Join(pasta, "console.db")
	for _, sufixo := range []string{"-journal", "-wal", "-shm"} {
		if _, e := os.Stat(atual + sufixo); !os.IsNotExist(e) {
			return errors.New("base com arquivos auxiliares. Preserve a pasta e revise o SQLite antes de restaurar")
		}
	}
	anterior := filepath.Join(pasta, "anterior-"+rand.Text()+".db")
	if erro = os.Rename(atual, anterior); erro != nil && !os.IsNotExist(erro) {
		return erro
	}
	if erro = os.Rename(caminho, atual); erro != nil {
		return errors.Join(erro, os.Rename(anterior, atual))
	}
	return os.Rename(origem, anterior+".mxb")
}
