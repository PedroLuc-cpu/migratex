package studio

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func terminoSQL(fim []byte, formato string) bool {
	marca := "-- PostgreSQL database dump complete"
	if formato == "SQL Cluster" {
		marca = "-- PostgreSQL database cluster dump complete"
	}
	linhas := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(fim), "\r\n", "\n")), "\n")
	for i := len(linhas) - 1; i >= 0; i-- {
		l := strings.TrimSpace(linhas[i])
		if l == "" || l == "--" || regexp.MustCompile(`^\\unrestrict [a-zA-Z0-9]+$`).MatchString(l) {
			continue
		}
		return l == marca
	}
	return false
}

// O reconhecimento é estrutural. Nunca iniciar o cluster para descobrir sua versão.
type marcasFisicas struct {
	versao              string
	controle, base, wal bool
	arquivos            int
	presentes           map[string]bool
}

func (m *marcasFisicas) observar(nome string, n int64) {
	m.arquivos++
	if m.presentes == nil {
		m.presentes = map[string]bool{}
	}
	raiz, _, _ := strings.Cut(nome, "/")
	switch raiz {
	case "base", "global", "pg_tblspc", "pg_wal", "pg_xlog", "backup_label", "backup_manifest", "tablespace_map", "PG_VERSION":
		m.presentes[raiz] = true
	}
	switch {
	case nome == "global/pg_control" && n > 0:
		m.controle = true
	case strings.HasPrefix(nome, "base/") && n > 0:
		m.base = true
	case n > 0 && (strings.HasPrefix(nome, "pg_xlog/") || strings.HasPrefix(nome, "pg_wal/")) && len(filepath.Base(nome)) == 24 && strings.Trim(filepath.Base(nome), "0123456789ABCDEF") == "":
		m.wal = true
	}
}
func (m *marcasFisicas) concluir(f fonte, formato string) (fonte, error) {
	f.fisico = *m
	f.Categoria = "Físico"
	f.Formato = formato
	f.SGBD = "PostgreSQL"
	f.Arquivos = m.arquivos
	f.Validacao = "Invalid"
	if !regexp.MustCompile(`^(9\.[0-6]|[1-9][0-9]{1,2})$`).MatchString(m.versao) {
		return f, errors.New("PG_VERSION ausente ou inválido")
	}
	f.Versao = m.versao
	f.Evidencia = "PG_VERSION · versão principal"
	if !m.controle || !m.base {
		return f, errors.New("cópia física incompleta. Confira global/pg_control e base")
	}
	f.Validacao = "RequiresManualIntervention"
	f.Diagnostico = "Cópia física identificada. Integridade do cluster e continuidade do WAL não verificadas. Inicialização e upgrade bloqueados."
	if !m.wal {
		f.Diagnostico += " Nenhum segmento WAL local identificado."
	}
	return f, nil
}
func identificarCluster(ctx context.Context, f fonte) (fonte, error) {
	raiz, e := os.OpenRoot(f.raiz)
	if e != nil {
		return f, errors.New("diretório físico inacessível")
	}
	defer raiz.Close()
	var m marcasFisicas
	if _, e = raiz.Lstat("postmaster.pid"); !errors.Is(e, fs.ErrNotExist) {
		return f, errors.New("possível cluster ativo. Selecione uma cópia offline")
	}
	e = fs.WalkDir(raiz.FS(), ".", func(nome string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return errors.New("leitura física interrompida")
		}
		if m.arquivos >= 500000 {
			return errors.New("limite de arquivos físicos excedido")
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			return errors.New("links e arquivos especiais não são aceitos em cópias físicas")
		}
		if nome == "PG_VERSION" {
			if info.Size() > 16 {
				return errors.New("PG_VERSION inválido")
			}
			b, e := raiz.ReadFile(nome)
			if e != nil {
				return errors.New("PG_VERSION inacessível")
			}
			m.versao = strings.TrimSpace(string(b))
		}
		m.observar(nome, info.Size())
		f.partes = append(f.partes, parte{nome, info.Size()})
		f.Bytes += info.Size()
		return nil
	})
	if e != nil {
		return f, e
	}
	return m.concluir(f, "PGDATA")
}

type leituraTar struct {
	ctx context.Context
	r   io.Reader
}

func (l leituraTar) Read(b []byte) (int, error) {
	if e := l.ctx.Err(); e != nil {
		return 0, e
	}
	return l.r.Read(b)
}
func identificarTar(ctx context.Context, f fonte) (fonte, error) {
	a, e := os.Open(filepath.Join(f.raiz, f.Nome))
	if e != nil {
		return f, errors.New("tar inacessível")
	}
	defer a.Close()
	tr := tar.NewReader(leituraTar{ctx, a})
	var m marcasFisicas
	vistos := map[string]bool{}
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return f, errors.New("tar incompleto ou leitura interrompida")
		}
		nome := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
		if !fs.ValidPath(nome) || strings.ContainsAny(nome, `\:`) || vistos[nome] {
			return f, errors.New("caminho inválido ou repetido no tar")
		}
		if len(vistos) >= 500000 || len(nome) > 1024 {
			return f, errors.New("limite de entradas tar excedido")
		}
		vistos[nome] = true
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg || nome == "postmaster.pid" {
			return f, errors.New("tar contém link, arquivo especial ou sinal de cluster ativo")
		}
		if nome == "PG_VERSION" {
			b, e := io.ReadAll(io.LimitReader(tr, 17))
			if e != nil || len(b) > 16 {
				return f, errors.New("PG_VERSION inválido no tar")
			}
			m.versao = string(bytes.TrimSpace(b))
		}
		m.observar(nome, h.Size)
	}
	if f.Formato == "tar" {
		f.SGBD = "PostgreSQL"
		f.Arquivos = 1
		f.Validacao = "Invalid"
		return f, nil
	}
	if m.versao == "" {
		return f, errors.New("tar sem assinatura de backup PostgreSQL reconhecida")
	}
	return m.concluir(f, "TAR físico")
}
