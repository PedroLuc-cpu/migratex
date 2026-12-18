package api

import (
	"context"
	"encoding/json"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecutarBackupSQL(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("requer Docker com PostgreSQL 9.3 e 18")
	}
	dir := t.TempDir()
	caminho := filepath.Join(dir, "original.sql")
	sql := "--\n-- PostgreSQL database dump\n--\nCREATE TABLE origem(id int PRIMARY KEY); INSERT INTO origem VALUES(47); CREATE TABLE filhos(id int REFERENCES origem(id), nome text); INSERT INTO filhos VALUES (47,NULL),(47,NULL); CREATE SEQUENCE seq_teste;\n-- PostgreSQL database dump complete\n"
	if e := os.WriteFile(caminho, []byte(sql), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Abrir(t.Context(), dir, admin, leitura, strings.Repeat("bc", 32))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Fechar()
	s.PastaDesktop = dir
	esperar := func(r Resposta, estado string) string {
		t.Helper()
		if r.Codigo != 202 {
			t.Fatal(r)
		}
		s.grupo.Wait()
		op, e := s.registro(r.Valor.(Operacao).ID)
		if e != nil || op.Estado != estado {
			if op.Tipo == "exportar-backup" {
				t.Logf("Relatório: %s", s.RelatorioFinal(op.ID).Valor)
			}
			t.Fatal(op, e)
		}
		return op.ID
	}
	id := esperar(s.ImportarBackup(caminho), "Completed")
	esperar(s.AnalisarBackup(id, studio.Limites{}), "Completed")
	criar := func(papel, serie string) string {
		return esperar(s.PrepararAmbiente(id, papel, serie, papel+" "+serie+" "+id), "Completed")
	}
	remover := func(ref string) {
		if r := s.Inspecionar(context.Background(), ref, studio.Pedido{Acao: "remover", Confirmacao: ref}); r.Codigo != 200 {
			t.Error(r)
		}
	}
	defer remover(criar("origem", "9.3"))
	for _, cancelar := range []bool{true, false} {
		func() {
			defer remover(criar("destino", "18"))
			r := esperar(s.CompararAmbientes(id), "Completed")
			p := esperar(s.PlanejarBackup(r, "", ""), "Completed")
			if s.ExecutarBackup(p, "EXECUTAR "+p).Codigo != 409 {
				t.Fatal("plano sem aprovação")
			}
			esperar(s.PlanejarBackup(r, p, "APROVAR "+p), "Completed")
			estado := "Completed"
			if cancelar {
				estado = "RecoveryRequired"
				s.Notificar = func(o Operacao) {
					if o.Tipo == "executar-backup" && strings.HasPrefix(o.Eventos[len(o.Eventos)-1], "psql ·") {
						s.Cancelar(o.ID)
					}
				}
			}
			if s.ExecutarBackup(p, "incorreta").Codigo != 400 {
				t.Fatal("confirmação inválida")
			}
			execucao := esperar(s.ExecutarBackup(p, "EXECUTAR "+p), estado)
			s.Notificar = nil
			if cancelar {
				if s.ValidarBackup(execucao, "").Codigo != 409 {
					t.Fatal("validação de execução parcial")
				}
			} else {
				arq := filepath.Join(dir, "atualizado.dump")
				validacao := esperar(s.ValidarBackup(execucao, arq), "CompletedWithWarnings")
				var rel relatorioFinal
				if r := s.RelatorioFinal(validacao); r.Codigo != 200 || json.Unmarshal(r.Valor.(json.RawMessage), &rel) != nil || rel.Resultado.RegistrosDestino != 3 || len(rel.Resultado.Tabelas) != 2 {
					t.Fatal("relatório ausente")
				}
				b, e := os.ReadFile(arq)
				if e != nil || !strings.HasPrefix(string(b), "PGDMP") {
					t.Fatal("arquivo inválido", e)
				}
			}
			if s.ExecutarBackup(p, "EXECUTAR "+p).Codigo != 409 {
				t.Fatal("plano repetido")
			}
		}()
	}
	depois, e := os.ReadFile(caminho)
	if e != nil || string(depois) != sql {
		t.Fatal("original alterado")
	}
}
