package postgres

import (
	"context"
	"errors"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"os"
	"path/filepath"
)

// VerificarBackup reabre somente o artefato local da operação e preserva o relatório original.
func (a Adaptador) VerificarBackup(ctx context.Context, pasta string, op u.Operacao) error {
	p := op.Plano
	b := op.Backup
	var nome, bin, prefixo, arquivo string
	var numero int
	switch p.Estrategia {
	case "logical":
		nome = "pg_restore"
		bin = a.Servidores[p.Destino.Alias].Binarios
		numero = p.Destino.Numero
		arquivo = filepath.Join(pasta, "banco.dump")
	case "physical":
		nome = "pg_verifybackup"
		prefixo = "origem/"
		bin = a.Servidores[p.Origem.Alias].Binarios
		numero = p.Origem.Numero
		arquivo = filepath.Join(pasta, "base")
	default:
		return errors.New("estratégia de backup desconhecida")
	}
	real, erro := filepath.EvalSymlinks(arquivo)
	if erro != nil || real != arquivo || arquivo != b.Arquivo {
		return errors.New("backup ausente ou caminho alterado")
	}
	assinatura, erro := identificar(ctx, pasta, bin, nome, principal(numero))
	if erro != nil || assinatura != p.Ferramentas[prefixo+nome] {
		return errors.New("ferramenta de verificação ausente ou alterada")
	}
	alvo := arquivo
	if p.Estrategia == "physical" {
		alvo = filepath.Join(arquivo, "backup_manifest")
	}
	if info, erro := os.Lstat(alvo); erro != nil || !info.Mode().IsRegular() {
		return errors.New("arquivo de backup inválido")
	}
	soma, erro := assinaturaArquivo(alvo)
	if erro != nil || soma != b.SHA256 {
		return errors.New("checksum do backup divergente")
	}
	if p.Estrategia == "physical" {
		_, erro = processo(ctx, pasta, bin, nome, nil, nil, arquivo)
		return erro
	}
	if erro = verificarDump(ctx, pasta, bin, &op); erro != nil {
		return erro
	}
	if op.Backup.Bytes != b.Bytes || op.Backup.SHA256 != b.SHA256 {
		return errors.New("backup modificado")
	}
	return nil
}
