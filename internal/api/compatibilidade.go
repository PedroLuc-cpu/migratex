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

func (s *Servidor) CompararAmbientes(id string) Resposta {
	if s.PastaDesktop == "" || id == "" {
		return recusar(400, "Selecione um workspace no Desktop")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	_, b, e := s.fonteStudio(id)
	var analise string
	if e != nil || s.db.QueryRow("SELECT a.id FROM analises_studio a JOIN operacoes o ON o.id=a.id WHERE a.workspace=? AND json_extract(o.registro,'$.Estado')='Completed' ORDER BY a.rowid DESC LIMIT 1", id).Scan(&analise) != nil {
		s.liberar()
		return recusar(400, "Conclua uma análise do backup")
	}
	par, ok := s.parAtivo(id)
	if !ok {
		s.liberar()
		return recusar(409, "Inicie e verifique a origem e o destino deste workspace")
	}
	op := Operacao{ID: rand.Text(), Tipo: "compatibilidade-backup", Origem: id, Destino: par.VersaoOrigem + " → " + par.VersaoDestino, Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local", Eventos: []string{"Pending"}}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		var inv studio.Analise
		dados, ok := s.InventarioBackup(analise).Valor.(json.RawMessage)
		if !ok || json.Unmarshal(dados, &inv) != nil {
			return errors.New("inventário indisponível")
		}
		r, e := par.Comparar(ctx, b, inv, avisar)
		if e != nil {
			return e
		}
		r.Workspace, r.Analise = id, analise
		claro, e := json.Marshal(r)
		if e != nil || len(claro) > 8<<20 {
			return errors.New("relatório excede o limite local")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, e = s.db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS riscos_studio(id TEXT PRIMARY KEY,workspace TEXT NOT NULL,relatorio BLOB NOT NULL)")
		if e != nil || !s.alterar("Compatibilidade do backup", op.ID, "INSERT INTO riscos_studio VALUES(?,?,?)", op.ID, id, s.cofre.Seal(nil, nil, claro, []byte("riscos:"+op.ID))) {
			return errors.New("falha ao salvar relatório de compatibilidade")
		}
		op.Resultado = r.Estado
		return nil
	})
}

func (s *Servidor) RiscosBackup(id string) Resposta {
	var dados []byte
	if s.PastaDesktop == "" || s.db.QueryRow("SELECT relatorio FROM riscos_studio WHERE id=?", id).Scan(&dados) != nil {
		return recusar(404, "Relatório indisponível")
	}
	claro, e := s.cofre.Open(nil, nil, dados, []byte("riscos:"+id))
	if e != nil || !json.Valid(claro) {
		return recusar(500, "Relatório inválido")
	}
	return sucesso(json.RawMessage(claro))
}

func (s *Servidor) parAtivo(id string) (studio.ParAmbientes, bool) {
	var par studio.ParAmbientes
	localizar := func(papel string, ref *studio.Referencia, v *string) bool {
		return s.db.QueryRow("SELECT a.id,a.container,a.versao FROM ambientes_studio a JOIN operacoes o ON o.id=a.id WHERE a.workspace=? AND a.estado='Available' AND json_extract(o.registro,'$.Tipo')=? AND json_extract(o.registro,'$.Estado')='Completed' ORDER BY a.rowid DESC LIMIT 1", id, "ambiente-"+papel).Scan(&ref.ID, &ref.Container, v) == nil
	}

	ok := localizar("origem", &par.Origem, &par.VersaoOrigem) && localizar("destino", &par.Destino, &par.VersaoDestino)
	return par, ok
}

// A preferência é vinculada à execução. O parecer automático permanece intacto.
func (s *Servidor) EscolherEstrategia(ctx context.Context, id, codigo string) Resposta {
	if s.PastaDesktop == "" || id == "" {
		return recusar(400, "Selecione o relatório no Desktop")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	dados, ok := s.RiscosBackup(id).Valor.(json.RawMessage)
	var r studio.RelatorioRiscos
	if !ok || json.Unmarshal(dados, &r) != nil || r.Estrategia == nil {
		return recusar(409, "Refaça a análise de compatibilidade")
	}
	if e := r.Estrategia.Selecionar(codigo); e != nil {
		return recusar(400, e.Error())
	}
	if _, msg := s.revalidar(ctx, id, r, func(string) {}); msg != "" {
		return recusar(409, msg)
	}
	r.Estrategia.Escolha = codigo
	claro, e := json.Marshal(r)
	if e != nil || ctx.Err() != nil || !s.alterar("Selecionar estratégia "+codigo, id, "UPDATE riscos_studio SET relatorio=? WHERE id=?", s.cofre.Seal(nil, nil, claro, []byte("riscos:"+id)), id) {
		return recusar(500, "Não foi possível salvar a preferência")
	}
	return sucesso(codigo)
}

type basePlano struct {
	par     studio.ParAmbientes
	caminho string
	backup  studio.Backup
}

func (s *Servidor) revalidar(ctx context.Context, id string, r studio.RelatorioRiscos, avisar func(string)) (basePlano, string) {
	copia := *r.Estrategia
	r.Estrategia = &copia
	var ultimo, inventario string
	q := "SELECT id FROM operacoes WHERE json_extract(registro,'$.Origem')=? AND json_extract(registro,'$.Tipo')=? ORDER BY rowid DESC LIMIT 1"
	par, ativo := s.parAtivo(r.Workspace)
	caminho, b, erro := s.fonteStudio(r.Workspace)
	if !ativo || erro != nil || b.SHA256 != r.SHA256 || par.Origem.ID != r.Origem || par.Destino.ID != r.Destino ||
		s.db.QueryRow(q, r.Workspace, "compatibilidade-backup").Scan(&ultimo) != nil || ultimo != id ||
		s.db.QueryRow(q, r.Workspace, "analisar-backup").Scan(&inventario) != nil || inventario != r.Analise {
		return basePlano{}, "Ambientes ou análise desatualizados. Verifique os ambientes e refaça a análise"
	}
	op, e := s.registro(id)
	if e != nil || op.Estado != "Completed" {
		return basePlano{}, "Relatório incompleto"
	}
	var inv studio.Analise
	bruto, ok := s.InventarioBackup(inventario).Valor.(json.RawMessage)
	if !ok || json.Unmarshal(bruto, &inv) != nil {
		return basePlano{}, "Inventário indisponível"
	}
	novo, e := par.Comparar(ctx, b, inv, avisar)
	if e != nil {
		return basePlano{}, e.Error()
	}

	r.Estrategia.Escolha = ""
	if !reflect.DeepEqual(r.Verificacoes, novo.Verificacoes) || !reflect.DeepEqual(r.Estrategia, novo.Estrategia) {
		return basePlano{}, "As evidências mudaram. Refaça a análise de compatibilidade"
	}

	return basePlano{par, caminho, b}, ""
}
