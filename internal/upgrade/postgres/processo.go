package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

func caminho(bin, nome string) (string, error) {
	switch nome {
	case "pg_dump", "pg_restore", "pg_upgrade", "pg_ctl", "pg_controldata", "pg_basebackup", "pg_verifybackup", "vacuumdb", "postgres":
	default:
		return "", errors.New("ferramenta não permitida")
	}
	if !filepath.IsAbs(bin) {
		return "", errors.New("bin_dir deve ser absoluto")
	}
	if runtime.GOOS == "windows" {
		nome += ".exe"
	}
	real, erro := filepath.EvalSymlinks(bin)
	if erro != nil || filepath.Clean(bin) != real {
		return "", errors.New("diretório de ferramentas inválido ou redirecionado")
	}
	if dir, erro := os.Stat(bin); erro != nil || !dir.IsDir() || runtime.GOOS != "windows" && dir.Mode()&0022 != 0 {
		return "", errors.New("diretório de binários inseguro")
	}
	p := filepath.Join(bin, nome)
	info, erro := os.Lstat(p)
	if erro != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && (info.Mode()&0111 == 0 || info.Mode()&0022 != 0) {
		return "", fmt.Errorf("binário ausente ou sem permissões seguras: %s", nome)
	}
	return p, nil
}

type captura struct {
	dados bytes.Buffer
	total int64
}

func (c *captura) Write(dados []byte) (int, error) {
	c.total += int64(len(dados))
	c.dados.Write(dados[:min(len(dados), 4096-c.dados.Len())])
	return len(dados), nil
}

func ambiente(pasta string, b *acesso) ([]string, func(), error) {
	amb := []string{"LC_ALL=C", "LANG=C", "PGCONNECT_TIMEOUT=10", "PATH=" + caminhoSistema(), "HOME=" + pasta, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	limpar := func() {}
	if b == nil {
		return amb, limpar, nil
	}
	amb = append(amb, "PGHOST="+b.host, "PGPORT="+b.porta, "PGUSER="+b.usuario, "PGDATABASE="+b.banco, "PGSSLMODE="+b.ssl)
	if b.ssl == "verify-full" {
		home, erro := os.UserHomeDir()
		if erro != nil {
			return nil, nil, errors.New("certificado raiz indisponível")
		}
		raiz := filepath.Join(home, ".postgresql", "root.crt")
		if runtime.GOOS == "windows" {
			raiz = filepath.Join(os.Getenv("APPDATA"), "postgresql", "root.crt")
		}
		amb = append(amb, "PGSSLROOTCERT="+raiz)
	}
	if b.senha != "" {
		arquivo, erro := os.CreateTemp("", "mx-pass-")
		if erro != nil {
			return nil, nil, errors.New("criar arquivo privado de autenticação")
		}
		limpar = func() { os.Remove(arquivo.Name()) }
		escapar := strings.NewReplacer("\\", "\\\\", ":", "\\:")
		_, erro = fmt.Fprintf(arquivo, "%s:%s:*:%s:%s\n", escapar.Replace(b.host), b.porta, b.usuario, escapar.Replace(b.senha))
		if fechar := arquivo.Close(); erro != nil || fechar != nil {
			limpar()
			return nil, nil, errors.New("preparar autenticação")
		}
		amb = append(amb, "PGPASSFILE="+arquivo.Name())
	}
	return amb, limpar, nil
}

func processo(ctx context.Context, pasta, bin, nome string, b *acesso, op *u.Operacao, args ...string) (string, error) {
	p, erro := caminho(bin, nome)
	if erro != nil {
		return "", erro
	}
	amb, limpar, erro := ambiente(pasta, b)
	if erro != nil {
		return "", erro
	}
	defer limpar()
	cmd := exec.CommandContext(ctx, p, args...)
	configurarProcesso(cmd)
	cmd.Dir = pasta
	cmd.Env = amb
	cmd.WaitDelay = 3 * time.Second
	var saida, falha captura
	cmd.Stdout = &saida
	cmd.Stderr = &falha
	inicio := time.Now()
	erro = cmd.Run()
	codigo := -1
	if cmd.ProcessState != nil {
		codigo = cmd.ProcessState.ExitCode()
	}
	if op != nil {
		op.Processos = append(op.Processos, u.Processo{Ferramenta: nome, Argumentos: args, Codigo: codigo, DuracaoMS: time.Since(inicio).Milliseconds(), BytesSaida: saida.total, BytesErro: falha.total})
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if erro != nil {
		return "", fmt.Errorf("%s falhou (código %d); confira permissões, logs do servidor e compatibilidade", nome, codigo)
	}
	return saida.dados.String(), nil
}

func assinaturaArquivo(caminho string) (string, error) {
	arquivo, erro := os.Open(caminho)
	if erro != nil {
		return "", erro
	}
	defer arquivo.Close()
	soma := sha256.New()
	if _, erro := io.Copy(soma, arquivo); erro != nil {
		return "", erro
	}
	return fmt.Sprintf("%x", soma.Sum(nil)), nil
}
func versaoBinario(texto string) int {
	partes := regexp.MustCompile(`\(PostgreSQL\) ([0-9]+)\.([0-9]+)`).FindStringSubmatch(texto)
	if partes == nil {
		return 0
	}
	maior, _ := strconv.Atoi(partes[1])
	menor, _ := strconv.Atoi(partes[2])
	if maior < 10 {
		return maior*100 + menor
	}
	return maior
}

func identificar(ctx context.Context, pasta, bin, nome string, major int) (string, error) {
	p, erro := caminho(bin, nome)
	if erro != nil {
		return "", erro
	}
	prazo, cancelar := context.WithTimeout(ctx, 10*time.Second)
	defer cancelar()
	saida, erro := processo(prazo, pasta, bin, nome, nil, nil, "--version")
	if erro != nil || versaoBinario(saida) != major {
		return "", fmt.Errorf("versão incompatível de %s", nome)
	}
	soma, erro := assinaturaArquivo(p)
	if erro != nil {
		return "", erro
	}
	return fmt.Sprintf("%s (PostgreSQL %d) sha256:%s", p, major, soma), nil
}
