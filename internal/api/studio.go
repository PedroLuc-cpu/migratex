package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

func (s *Servidor) ImportarBackup(caminho string) Resposta {
	if s.PastaDesktop == "" || !filepath.IsAbs(caminho) {
		return recusar(400, "Selecione um backup no Desktop")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	id := rand.Text()
	_, e := s.db.Exec("CREATE TABLE IF NOT EXISTS fontes_studio(id TEXT PRIMARY KEY, caminho BLOB NOT NULL)")
	if e != nil || !s.alterar("Importar backup", id, "INSERT INTO fontes_studio VALUES(?,?)", id, s.cofre.Seal(nil, nil, []byte(caminho), []byte("studio:"+id))) {
		s.liberar()
		return recusar(500, "Falha ao registrar workspace")
	}
	op := Operacao{ID: id, Tipo: "importar-backup", Origem: filepath.Base(caminho), Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local", Eventos: []string{"Pending"}}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		b, e := studio.Importar(ctx, caminho, avisar)
		op.Resultado = b
		return e
	})
}

func (s *Servidor) RestaurarBackup(id, confirmacao string) Resposta {
	if s.PastaDesktop == "" || id == "" || confirmacao != id {
		return recusar(400, "Confirme o identificador do workspace")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	claro, b, erro := s.fonteStudio(id)
	if erro != nil {
		s.liberar()
		return recusar(400, erro.Error())
	}
	if b.Formato != "SQL" && b.Formato != "custom" && b.Formato != "directory" && b.Formato != "tar" || b.Validacao != "Valid" && b.Validacao != "Warning" {
		s.liberar()
		return recusar(400, "Este backup exige revisão e não admite restauração lógica individual")
	}
	op := Operacao{ID: rand.Text(), Tipo: "restaurar-backup", Origem: id, Destino: "Análise isolada", Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local", Eventos: []string{"Pending", "Restauração confirmada para o workspace " + id}}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		if !s.prepararAmbientes() || !s.alterar("Criar ambiente", op.ID, "INSERT INTO ambientes_studio(id,workspace,estado) VALUES(?,?,'Creating')", op.ID, id) {
			return errors.New("falha ao registrar ambiente")
		}
		inv, e := studio.Restaurar(ctx, claro, b, avisar, studio.Retencao{ID: op.ID, Registrar: func(container string) error {
			if !s.alterar("Reter ambiente", op.ID, "UPDATE ambientes_studio SET container=?,estado='Restoring' WHERE id=?", container, op.ID) {
				return errors.New("falha ao registrar ambiente isolado")
			}
			return nil
		}})
		estado := "Available"
		if e != nil {
			estado = "Failed"
		}
		if !s.alterar("Restauração: "+estado, op.ID, "UPDATE ambientes_studio SET estado=?,versao=?,verificado=CURRENT_TIMESTAMP WHERE id=?", estado, inv.Servidor, op.ID) {
			return errors.New("falha ao salvar estado do ambiente")
		}
		if e == nil {
			inv.Workspace = id
			op.Resultado = inv
		}
		return e
	})
}

// ListaStudio mantém os inventários fora da listagem e dos eventos de progresso.
func (s *Servidor) ListaStudio() Resposta {
	linhas, e := s.db.Query(`SELECT json_remove(registro,'$.Resultado') FROM operacoes WHERE json_extract(registro,'$.Tipo') IN ('importar-backup','restaurar-backup','analisar-backup','ambiente-origem','ambiente-destino','ambiente-baixar','compatibilidade-backup','plano-backup','aprovar-backup','executar-backup','validar-backup','exportar-backup') ORDER BY rowid DESC`)
	if e != nil {
		return recusar(500, "Falha ao consultar o Studio")
	}
	defer linhas.Close()
	lista := []json.RawMessage{}
	for linhas.Next() {
		var b []byte
		if linhas.Scan(&b) != nil {
			return recusar(500, "Falha na leitura do workspace")
		}
		lista = append(lista, b)
	}
	if linhas.Err() != nil {
		return recusar(500, "Histórico indisponível")
	}
	return sucesso(lista)
}

func (s *Servidor) fonteStudio(id string) (string, studio.Backup, error) {
	origem, e := s.registro(id)
	var caminho []byte
	if e != nil || origem.Tipo != "importar-backup" || origem.Estado != "Completed" || s.db.QueryRow("SELECT caminho FROM fontes_studio WHERE id=?", id).Scan(&caminho) != nil {
		return "", studio.Backup{}, errors.New("Importação indisponível. Confira o histórico.")
	}
	claro, e := s.cofre.Open(nil, nil, caminho, []byte("studio:"+id))
	dados, err := json.Marshal(origem.Resultado)
	var b studio.Backup
	if errors.Join(e, err) != nil || json.Unmarshal(dados, &b) != nil || b.SHA256 == "" {
		return "", studio.Backup{}, errors.New("Metadados inválidos. Reimporte o arquivo.")
	}

	return string(claro), b, nil
}
