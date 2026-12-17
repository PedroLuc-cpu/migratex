package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

func (a Adaptador) conferirBanco(ctx context.Context, previsto u.Banco) error {
	real, erro := a.Inspecionar(ctx, previsto.Alias)
	if erro != nil {
		return erro
	}
	real.Bytes = previsto.Bytes
	// A persistência JSON pode converter coleções vazias em nil.
	if !reflect.DeepEqual(real, previsto) {
		return fmt.Errorf("mudança detectada em %s; gere novo plano", previsto.Alias)
	}
	return nil
}

func (l logica) Executar(ctx context.Context, e *u.Execucao) error {
	op := &e.Operacao
	p := op.Plano
	origem, erro := l.acesso(p.Origem.Alias)
	if erro != nil {
		return erro
	}
	destino, erro := l.acesso(p.Destino.Alias)
	if erro != nil {
		return erro
	}
	for _, b := range []acesso{origem, destino} {
		conexao, erro := b.conectar(ctx)
		if erro != nil {
			return erro
		}
		defer fechar(conexao)
		var livre bool
		if conexao.QueryRow(ctx, "SELECT pg_try_advisory_lock(731892376423012::bigint)").Scan(&livre) != nil || !livre {
			return errors.New("não foi possível obter o lock de upgrade")
		}
	}
	arquivo := filepath.Join(e.Pasta, "banco.dump")
	op.Backup = u.Backup{Arquivo: arquivo, Formato: "custom", Criado: time.Now().UTC()}
	if erro := e.Etapa(ctx, "Criar backup", false, func() error {
		_, erro := processo(ctx, e.Pasta, destino.Binarios, "pg_dump", &origem, op, "--no-password", "--format=custom", "--quote-all-identifiers", "--file", arquivo)
		return erro
	}); erro != nil {
		return erro
	}
	if erro := e.Etapa(ctx, "Verificar backup", false, func() error {
		return verificarDump(ctx, e.Pasta, destino.Binarios, op)
	}); erro != nil {
		return erro
	}
	if erro := l.conferirBanco(ctx, p.Origem); erro != nil {
		return erro
	}
	if erro := l.semConsultas().conferirBanco(ctx, p.Destino); erro != nil {
		return erro
	}
	soma, erro := assinaturaArquivo(arquivo)
	if erro != nil || soma != op.Backup.SHA256 {
		return errors.New("backup alterado antes do restore")
	}
	return e.Etapa(ctx, "Restaurar banco", true, func() error {
		_, erro := processo(ctx, e.Pasta, destino.Binarios, "pg_restore", &destino, op, "--no-password", "--exit-on-error", "--single-transaction", "--dbname", destino.banco, arquivo)
		return erro
	})
}

func verificarDump(ctx context.Context, pasta, bin string, op *u.Operacao) error {
	arquivo := op.Backup.Arquivo
	info, erro := os.Lstat(arquivo)
	if erro != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("arquivo de backup inválido")
	}
	op.Backup.Bytes = info.Size()
	soma, erro := assinaturaArquivo(arquivo)
	if erro != nil {
		return erro
	}
	for _, args := range [][]string{{"--list", arquivo}, {"--file", os.DevNull, arquivo}} {
		if _, erro := processo(ctx, pasta, bin, "pg_restore", nil, op, args...); erro != nil {
			return erro
		}
	}
	atual, erro := assinaturaArquivo(arquivo)
	if erro != nil || atual != soma {
		return errors.New("backup mudou durante a verificação")
	}
	op.Backup.SHA256 = soma
	op.Backup.Verificado = true
	return nil
}
