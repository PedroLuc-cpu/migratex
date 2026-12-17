// Package studio prepara backups PostgreSQL para análise isolada.
package studio

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Backup struct {
	Nome, Formato, SGBD, Versao, SHA256, Validacao string
	Bytes                                          int64
	Importado                                      time.Time
}
type parte struct {
	nome    string
	tamanho int64
}
type fonte struct {
	Backup
	raiz   string
	partes []parte
}

func identificar(caminho string) (fonte, error) {
	f := fonte{Backup: Backup{Nome: filepath.Base(caminho), Importado: time.Now().UTC(), Validacao: "Unsupported"}, raiz: filepath.Dir(caminho)}
	info, e := os.Lstat(caminho)
	if e != nil || info.Mode()&os.ModeSymlink != 0 {
		return f, errors.New("selecione um backup local acessível sem links")
	}
	cabecalho := caminho
	if info.IsDir() {
		f.raiz = caminho
		cabecalho = filepath.Join(caminho, "toc.dat")
		itens, e := os.ReadDir(caminho)
		if e != nil {
			return f, errors.New("diretório inacessível")
		}
		permitido := regexp.MustCompile(`^(toc\.dat|[0-9]+\.dat|blob_[0-9]+\.dat|blobs(_[0-9]+)?\.toc)(\.(gz|lz4|zst))?$`)
		for _, item := range itens {
			i, e := item.Info()
			if e != nil || !i.Mode().IsRegular() || !permitido.MatchString(item.Name()) {
				return f, errors.New("diretório contém entradas estranhas ao pg_dump")
			}
			f.partes = append(f.partes, parte{item.Name(), i.Size()})
			f.Bytes += i.Size()
		}
	} else if info.Mode().IsRegular() {
		f.partes = []parte{{info.Name(), info.Size()}}
		f.Bytes = info.Size()
	} else {
		return f, errors.New("selecione um arquivo regular ou diretório pg_dump")
	}
	arquivo, e := os.Open(cabecalho)
	if e != nil {
		return f, errors.New("backup ou toc.dat inacessível")
	}
	b, e := io.ReadAll(io.LimitReader(arquivo, 65536))
	if errors.Join(e, arquivo.Close()) != nil {
		return f, errors.New("falha ao ler o cabeçalho")
	}
	switch {
	case info.IsDir() && bytes.HasPrefix(b, []byte("PGDMP")):
		f.Formato = "directory"
	case info.IsDir():
		return f, errors.New("toc.dat incompatível")
	case bytes.HasPrefix(b, []byte("PGDMP")):
		f.Formato = "custom"
	case bytes.HasPrefix(b, []byte("toc.dat\x00")):
		h, e := tar.NewReader(bytes.NewReader(b)).Next()
		if e != nil || h.Name != "toc.dat" || !bytes.HasPrefix(b[512:], []byte("PGDMP")) {
			return f, errors.New("arquivo tar PostgreSQL inválido")
		}
		f.Formato = "tar"
	case strings.HasPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "--\n-- PostgreSQL database dump\n"):
		f.Formato = "SQL"
		f.Versao = versao(b)
	default:
		return f, errors.New("formato não suportado. Use uma saída do pg_dump")
	}
	f.SGBD = "PostgreSQL"
	f.Validacao = "Invalid"
	return f, nil
}
func versao(b []byte) string {
	m := regexp.MustCompile(`Dumped from database version:?\s+([0-9]+(?:\.[0-9]+)*)`).FindSubmatch(b)
	if len(m) > 1 {
		return string(m[1])
	}
	return ""
}

type progresso struct {
	ctx                  context.Context
	feito, total, ultimo int64
	avisar               func(string)
}

func (p *progresso) Write(b []byte) (int, error) {
	if p.ctx.Err() != nil {
		return 0, p.ctx.Err()
	}
	p.feito += int64(len(b))
	if p.total > 0 && p.feito*10/p.total > p.ultimo {
		p.ultimo = p.feito * 10 / p.total
		p.avisar(fmt.Sprintf("%d de %d bytes lidos", p.feito, p.total))
	}
	return len(b), nil
}

// Para diretórios o manifesto inclui o nome e o tamanho antes dos bytes de cada parte.
func (f fonte) copiar(ctx context.Context, w io.Writer, avisar func(string)) (string, error) {
	raiz, e := os.OpenRoot(f.raiz)
	if e != nil {
		return "", errors.New("pasta de origem indisponível")
	}
	defer raiz.Close()
	h := sha256.New()
	p := &progresso{ctx: ctx, total: f.Bytes, avisar: avisar}
	pacote := tar.NewWriter(w)
	for _, item := range f.partes {
		nome := "backup"
		if f.Formato == "directory" {
			nome = "backup/" + item.nome
			fmt.Fprintf(h, "%s:%d:", item.nome, item.tamanho)
		}
		if e = pacote.WriteHeader(&tar.Header{Name: nome, Size: item.tamanho, Mode: 0600}); e != nil {
			return "", e
		}
		info, e := raiz.Lstat(item.nome)
		if e != nil || !info.Mode().IsRegular() || info.Size() != item.tamanho {
			return "", errors.New("arquivo alterado durante a leitura")
		}
		a, e := raiz.Open(item.nome)
		if e != nil {
			return "", errors.New("arquivo indisponível")
		}
		_, e = io.Copy(io.MultiWriter(h, p, pacote), a)
		if errors.Join(e, a.Close()) != nil {
			return "", errors.New("leitura interrompida ou backup incompleto")
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), pacote.Close()
}
