package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

func (s *Servidor) ExecutarBackup(id, confirmacao string) Resposta {
	if s.PastaDesktop == "" || id == "" || confirmacao != "EXECUTAR "+id {
		return recusar(400, "Confirme o identificador do plano")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação em andamento")
	}
	agendado := false
	defer func() {
		if !agendado {
			s.liberar()
		}
	}()
	var p studio.PlanoBackup
	var ultimo string
	dados, ok := s.PlanoBackup(id).Valor.(json.RawMessage)
	if !ok || json.Unmarshal(dados, &p) != nil || p.ID != id || p.Aprovado == nil || len(p.Bloqueios) != 0 ||
		s.db.QueryRow("SELECT id FROM planos_studio WHERE relatorio=? ORDER BY rowid DESC LIMIT 1", p.Relatorio).Scan(&ultimo) != nil || ultimo != id {
		return recusar(409, "Exige o plano aprovado mais recente, sem impedimentos")
	}
	var r studio.RelatorioRiscos
	dados, ok = s.RiscosBackup(p.Relatorio).Valor.(json.RawMessage)
	if !ok || json.Unmarshal(dados, &r) != nil || r.Estrategia == nil || r.Workspace != p.Workspace || r.Estrategia.Escolha != p.Preferencia {
		return recusar(409, "Relatório alterado. Gere outro plano")
	}
	_, e := s.db.Exec("CREATE TABLE IF NOT EXISTS execucoes_studio(plano TEXT PRIMARY KEY,destino TEXT UNIQUE NOT NULL,operacao TEXT UNIQUE NOT NULL)")
	var usado bool
	if e != nil || s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM execucoes_studio WHERE plano=? OR destino=?)", id, p.Destino).Scan(&usado) != nil || usado {
		return recusar(409, "Plano ou destino já utilizado. Consulte o histórico e prepare um novo destino")
	}
	op := Operacao{ID: rand.Text(), Tipo: "executar-backup", Origem: p.Workspace, Destino: id, Inicio: time.Now().UTC(), Estado: "Pending", Responsavel: "Administrador local", Eventos: []string{"Execução confirmada · " + p.Titulo + " · " + p.VersaoOrigem + " → " + p.VersaoDestino}}
	agendado = true
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		avisar("Revalidando plano e ambientes")
		base, msg := s.revalidar(ctx, p.Relatorio, r, avisar)
		if msg != "" {
			return errors.New(msg)
		}
		novo, e := base.par.RevalidarPlano(ctx, base.caminho, base.backup, r, avisar, p)
		if e != nil {
			return e
		}
		novo.Relatorio = p.Relatorio
		if e = conferirPlano(p, novo); e != nil {
			return e
		}
		reservado := false
		e = base.par.ExecutarPlano(ctx, p, base.caminho, base.backup, avisar, func() error {
			if !s.alterar("Reservar destino para execução", op.ID, "INSERT INTO execucoes_studio(plano,destino,operacao) VALUES(?,?,?)", id, p.Destino, op.ID) {
				return errors.New("destino já reservado ou falha de auditoria")
			}
			reservado = true
			return nil
		})
		if reservado {
			estado := "Available"
			if e != nil {
				estado = "RecoveryRequired"
				op.Estado = estado
			}
			if !s.alterar("Execução: "+estado, op.ID, "UPDATE ambientes_studio SET estado=?,verificado=CURRENT_TIMESTAMP WHERE id=?", estado, p.Destino) {
				op.Estado = "RecoveryRequired"
				return errors.New("verifique o destino. Falha ao registrar estado final")
			}
		}
		return e
	})
}
