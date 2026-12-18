package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

type relatorioFinal struct {
	Plano                             studio.PlanoBackup
	Execucao                          Operacao
	Validacao                         string
	Inicio, Fim                       time.Time
	DuracaoExecucao, DuracaoValidacao string
	Resultado                         studio.Conferencia
}

func (s *Servidor) RelatorioFinal(id string) Resposta {
	var dados []byte
	if s.PastaDesktop == "" || s.db.QueryRow("SELECT dados FROM validacoes_studio WHERE id=?", id).Scan(&dados) != nil {
		return recusar(404, "Relatório indisponível")
	}
	claro, e := s.cofre.Open(nil, nil, dados, []byte("validacao:"+id))
	if e != nil || !json.Valid(claro) {
		return recusar(500, "Relatório inválido")
	}
	return sucesso(json.RawMessage(claro))
}

func (s *Servidor) ValidarBackup(id, caminho string) Resposta {
	if s.PastaDesktop == "" || id == "" || caminho != "" && (!filepath.IsAbs(caminho) || filepath.Ext(caminho) != ".dump") {
		return recusar(400, "Escolha um novo arquivo .dump")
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
	exec, e := s.registro(id)
	if e != nil || exec.Tipo != "executar-backup" || exec.Estado != "Completed" || exec.Fim == nil {
		return recusar(409, "Selecione uma execução concluída")
	}
	var p studio.PlanoBackup
	dados, ok := s.PlanoBackup(exec.Destino).Valor.(json.RawMessage)
	var reservado bool
	if !ok || json.Unmarshal(dados, &p) != nil || p.ID != exec.Destino || p.Workspace != exec.Origem || p.Aprovado == nil || s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM execucoes_studio WHERE plano=? AND destino=? AND operacao=?)", p.ID, p.Destino, id).Scan(&reservado) != nil || !reservado {
		return recusar(409, "Vínculo da execução inválido")
	}
	vo, _, _ := strings.Cut(p.VersaoOrigem, " ")
	vd, _, _ := strings.Cut(p.VersaoDestino, " ")
	par := studio.ParAmbientes{VersaoOrigem: vo, VersaoDestino: vd}
	localizar := func(ref *studio.Referencia, codigo, versao string) bool {
		return s.db.QueryRow("SELECT id,container FROM ambientes_studio WHERE workspace=? AND id=? AND versao=? AND estado='Available'", p.Workspace, codigo, versao).Scan(&ref.ID, &ref.Container) == nil
	}
	if !localizar(&par.Origem, p.Origem, vo) || !localizar(&par.Destino, p.Destino, vd) {
		return recusar(409, "Reative os dois ambientes originais do plano")
	}
	if _, e = s.db.Exec("CREATE TABLE IF NOT EXISTS validacoes_studio(id TEXT PRIMARY KEY,execucao TEXT NOT NULL,dados BLOB NOT NULL)"); e != nil {
		return recusar(500, "Falha ao preparar histórico")
	}
	op := Operacao{ID: rand.Text(), Tipo: "validar-backup", Origem: p.Workspace, Destino: id, Inicio: time.Now().UTC(), Estado: "Pending", Responsavel: "Administrador local", Eventos: []string{"Validação do plano " + p.ID}}
	if caminho != "" {
		op.Tipo = "exportar-backup"
	}
	agendado = true
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		c, err := par.ValidarResultado(ctx, p, avisar)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			c.Estado = "RequiresManualIntervention"
			c.Avisos = append(c.Avisos, err.Error())
		}
		fim := time.Now().UTC()
		rel := relatorioFinal{Plano: p, Execucao: exec, Validacao: op.ID, Inicio: op.Inicio, Fim: fim, DuracaoExecucao: exec.Fim.Sub(exec.Inicio).Round(time.Millisecond).String(), DuracaoValidacao: fim.Sub(op.Inicio).Round(time.Millisecond).String(), Resultado: c}
		claro, e := json.Marshal(rel)
		if e != nil || !s.alterar("Registrar validação", op.ID, "INSERT INTO validacoes_studio VALUES(?,?,?)", op.ID, id, s.cofre.Seal(nil, nil, claro, []byte("validacao:"+op.ID))) {
			return errors.New("falha ao persistir relatório")
		}
		avisar("Relatório salvo · " + c.Estado)
		if err != nil {
			return err
		}
		if c.Estado == "Failed" {
			return errors.New("divergências detectadas. Consulte o relatório antes de prosseguir")
		}
		if caminho != "" {
			if e := par.Destino.ExportarResultado(ctx, c.BancoDestino, caminho, avisar); e != nil {
				return e
			}
		}
		op.Estado = c.Estado
		return nil
	})
}
