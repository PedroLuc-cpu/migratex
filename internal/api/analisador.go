package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

// O resumo da operação permanece leve. O inventário cifrado só é aberto
// pelo binding do Desktop ao selecionar uma análise concluída.
func (s *Servidor) AnalisarBackup(id string, l studio.Limites) Resposta {
	if s.PastaDesktop == "" || id == "" {
		return recusar(400, "Selecione um workspace no Desktop")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	caminho, b, e := s.fonteStudio(id)
	if e != nil {
		s.liberar()
		return recusar(400, e.Error())
	}
	_, e = s.db.Exec("CREATE TABLE IF NOT EXISTS analises_studio(id TEXT PRIMARY KEY, workspace TEXT NOT NULL, versao TEXT NOT NULL, inventario BLOB NOT NULL)")
	if e != nil {
		s.liberar()
		return recusar(500, "Falha ao preparar histórico do Analyzer")
	}
	op := Operacao{ID: rand.Text(), Tipo: "analisar-backup", Origem: id, Destino: b.Formato, Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local", Eventos: []string{"Analyzer " + studio.VersaoAnalisador}}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		r, e := studio.Analisar(ctx, caminho, b, l, avisar)
		if e != nil {
			return e
		}
		avisar("Salvando inventário cifrado")
		dados, e := json.Marshal(r)
		if e != nil || len(dados) > 32<<20 {
			return errors.New("inventário excedeu o limite local. Reduza o limite de objetos")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !s.alterar("Analisar backup", op.ID, "INSERT INTO analises_studio VALUES(?,?,?,?)", op.ID, id, r.Versao, s.cofre.Seal(nil, nil, dados, []byte("analise:"+op.ID))) {
			return errors.New("falha ao persistir análise")
		}
		op.Resultado = map[string]any{"Versao": r.Versao, "Entradas": len(r.Objetos), "Avisos": len(r.Avisos)}
		return nil
	})
}
func (s *Servidor) InventarioBackup(id string) Resposta {
	var dados []byte
	if s.PastaDesktop == "" || s.db.QueryRow("SELECT inventario FROM analises_studio WHERE id=?", id).Scan(&dados) != nil {
		return recusar(404, "Inventário indisponível")
	}
	claro, e := s.cofre.Open(nil, nil, dados, []byte("analise:"+id))
	if e != nil || !json.Valid(claro) {
		return recusar(500, "Não foi possível validar o inventário local")
	}
	return sucesso(json.RawMessage(claro))
}
