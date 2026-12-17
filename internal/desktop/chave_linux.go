package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func diretorio() (string, error) {
	p := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(p) {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		p = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(p, "migratex"), nil
}
func chave(pasta string) (string, error) {
	ctx, fim := context.WithTimeout(context.Background(), time.Minute)
	defer fim()
	const programa = "/usr/bin/secret-tool"
	consultar := func() string {
		v, erro := exec.CommandContext(ctx, programa, "lookup", "application", "migratex", "perfil", pasta).Output()
		if erro != nil {
			return ""
		}
		return strings.TrimSpace(string(v))
	}
	segredo := consultar()
	if segredo == "" {
		if _, e := os.Stat(filepath.Join(pasta, "console.db")); !os.IsNotExist(e) {
			return "", errors.New("desbloqueie o Secret Service")
		}
		valor := make([]byte, 32)
		rand.Read(valor)
		segredo = hex.EncodeToString(valor)
		cmd := exec.CommandContext(ctx, programa, "store", "--label=MigrateX", "application", "migratex", "perfil", pasta)
		cmd.Stdin = bytes.NewBufferString(segredo)
		if cmd.Run() != nil || consultar() != segredo {
			return "", errors.New("instale libsecret-tools e desbloqueie o cofre da sessão")
		}
	}
	return segredo, nil
}
func abrirPasta(pasta string) error { return exec.Command("/usr/bin/xdg-open", pasta).Run() }
