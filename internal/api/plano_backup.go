package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

func (s *Servidor) PlanoBackup(id string) Resposta {
	var dados []byte
	if s.PastaDesktop == "" || s.db.QueryRow("SELECT plano FROM planos_studio WHERE id=?", id).Scan(&dados) != nil {
		return recusar(404, "Plano indisponível")
	}
	claro, e := s.cofre.Open(nil, nil, dados, []byte("plano:"+id))
	if e != nil || !json.Valid(claro) {
		return recusar(500, "Plano inválido")
	}
	return sucesso(json.RawMessage(claro))
}

func aprovarPlano(anterior, atual studio.PlanoBackup, agora time.Time) (studio.PlanoBackup, error) {
	if anterior.Aprovado != nil {
		return anterior, errors.New("plano já aprovado")
	}
	if e := conferirPlano(anterior, atual); e != nil {
		return anterior, e
	}
	anterior.Aprovado = &agora
	return anterior, nil
}
func conferirPlano(anterior, atual studio.PlanoBackup) error {
	anterior.Aprovado = nil
	if len(anterior.Bloqueios) > 0 || len(atual.Bloqueios) > 0 {
		return errors.New("plano bloqueado")
	}
	atual.ID, atual.Criado = anterior.ID, anterior.Criado
	// A disponibilidade do volume oscila. Exija a reserva, sem exigir igualdade byte a byte.
	atual.Livre = anterior.Livre
	if !reflect.DeepEqual(anterior, atual) {
		return errors.New("as evidências mudaram. Gere outro plano")
	}
	return nil
}

func (s *Servidor) PlanejarBackup(id, plano, confirmacao string) Resposta {
	if s.PastaDesktop == "" || id == "" || plano != "" && confirmacao != "APROVAR "+plano {
		return recusar(400, "Confirme o identificador do plano")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	agendado := false
	defer func() {
		if !agendado {
			s.liberar()
		}
	}()
	var r studio.RelatorioRiscos
	dados, ok := s.RiscosBackup(id).Valor.(json.RawMessage)
	if !ok || json.Unmarshal(dados, &r) != nil || r.Estrategia == nil || r.Estrategia.Automatica == "" {
		return recusar(409, "Resolva os impedimentos e refaça a análise de compatibilidade")
	}
	if plano == "" && r.Estrategia.Automatica == "preparar-oids" && confirmacao != "PREPARAR "+id {
		return recusar(400, "Confirme o descarte dos OIDs na cópia temporária")
	}
	_, e := s.db.Exec("CREATE TABLE IF NOT EXISTS planos_studio(id TEXT PRIMARY KEY,relatorio TEXT NOT NULL,plano BLOB NOT NULL)")
	if e != nil {
		return recusar(500, "Falha ao preparar histórico de planos")
	}
	tipo := "plano-backup"
	var anterior studio.PlanoBackup
	if plano != "" {
		tipo = "aprovar-backup"
		var ultimo string
		bruto, ok := s.PlanoBackup(plano).Valor.(json.RawMessage)
		op, erro := s.registro(plano)
		if !ok || erro != nil || op.Estado != "Completed" || json.Unmarshal(bruto, &anterior) != nil || anterior.ID != plano || anterior.Relatorio != id || anterior.Aprovado != nil || len(anterior.Bloqueios) > 0 ||
			s.db.QueryRow("SELECT id FROM planos_studio WHERE relatorio=? ORDER BY rowid DESC LIMIT 1", id).Scan(&ultimo) != nil || ultimo != plano {
			return recusar(409, "Confira o plano mais recente e seus impedimentos")
		}
	}
	op := Operacao{ID: rand.Text(), Tipo: tipo, Origem: r.Workspace, Destino: id, Inicio: time.Now().UTC(), Estado: "Pending", Responsavel: "Administrador local", Eventos: []string{"Pending"}}
	agendado = true
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		base, msg := s.revalidar(ctx, id, r, avisar)
		if msg != "" {
			return errors.New(msg)
		}
		var p studio.PlanoBackup
		var err error
		if plano == "" {
			p, err = base.par.Simular(ctx, base.caminho, base.backup, r, avisar)
		} else {
			p, err = base.par.RevalidarPlano(ctx, base.caminho, base.backup, r, avisar, anterior)
		}
		if err != nil {
			return err
		}
		p.ID, p.Relatorio, p.Criado = op.ID, id, time.Now().UTC()
		if plano != "" {
			p, err = aprovarPlano(anterior, p, time.Now().UTC())
			if err != nil {
				return err
			}
		}
		claro, err := json.Marshal(p)
		if err != nil || len(claro) > 12<<20 {
			return errors.New("plano excede o limite local")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cifrado := s.cofre.Seal(nil, nil, claro, []byte("plano:"+p.ID))
		if plano == "" {
			if !s.alterar("Simular plano", p.ID, "INSERT INTO planos_studio VALUES(?,?,?)", p.ID, id, cifrado) {
				return errors.New("falha ao gravar plano")
			}
		} else if !s.alterar("Aprovar plano", p.ID, "UPDATE planos_studio SET plano=? WHERE id=? AND relatorio=?", cifrado, p.ID, id) {
			return errors.New("falha ao aprovar plano")
		}
		op.Resultado = p.ID
		return nil
	})
}
