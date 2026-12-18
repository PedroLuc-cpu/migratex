package studio

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// Recupera somente cópia integral simples, sem tablespaces externos.
// Nunca inicia o servidor com configurações ou autenticação do backup.
func (a ambiente) recuperarBase(ctx context.Context, f fonte, avisar func(string)) error {
	pasta := a.pasta()
	copia := pasta + "/backup"
	if !f.fisico.wal || !f.fisico.presentes["backup_manifest"] || !f.fisico.presentes["backup_label"] || f.fisico.presentes["tablespace_map"] || f.fisico.presentes["pg_tblspc"] {
		return errors.New("exige pg_basebackup integral com manifesto e WAL local, sem tablespaces externos")
	}
	for _, item := range f.partes {
		switch filepath.ToSlash(item.nome) {
		case "standby.signal", "recovery.signal", "postmaster.pid", "recovery.conf":
			return errors.New("recuperação especial ou cluster ativo. Inicialização bloqueada")
		}
	}
	avisar("Verificando manifesto e WAL com pg_verifybackup")
	if _, e := a.executar(ctx, "pg_verifybackup", "--exit-on-error", copia); e != nil {
		return errors.New("pg_verifybackup não confirmou a cópia física")
	}
	dados := pasta + "/analise"
	for _, args := range [][]string{
		{"mv", copia, dados}, {"chmod", "0700", dados},
		{"truncate", "-s", "0", dados + "/postgresql.conf", dados + "/postgresql.auto.conf", dados + "/pg_ident.conf"},
	} {
		if _, e := a.executar(ctx, args...); e != nil {
			return errors.New("falha ao preparar a cópia privada do cluster")
		}
	}
	pastas := []string{"mkdir", "-p"}
	for _, p := range strings.Fields("pg_commit_ts pg_dynshmem pg_logical/mappings pg_logical/snapshots pg_multixact/members pg_multixact/offsets pg_notify pg_replslot pg_serial pg_snapshots pg_stat pg_stat_tmp pg_subtrans pg_tblspc pg_twophase pg_wal/archive_status pg_wal/summaries") {
		pastas = append(pastas, dados+"/"+p)
	}
	if _, e := a.executar(ctx, pastas...); e != nil {
		return errors.New("falha ao recompor diretórios de trabalho")
	}
	if _, e := a.rodar(ctx, strings.NewReader("local all postgres trust\n"), 0, "exec", "-i", a.id, "tee", dados+"/pg_hba.conf"); e != nil {
		return errors.New("falha ao restringir autenticação da cópia")
	}
	avisar("Recuperando WAL no volume privado")
	if _, e := a.executar(ctx, "pg_ctl", "-D", dados, "-l", pasta+"/servidor.log", "-o", "-k /tmp -c listen_addresses=''", "-w", "start"); e != nil {
		return errors.New("não foi possível recuperar o cluster com a configuração isolada")
	}
	return nil
}
