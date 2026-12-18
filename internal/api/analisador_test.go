package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pedroluc-cpu/migratex/internal/studio"
)

func TestHistoricoAnalyzer(t *testing.T) {
	dir := t.TempDir()
	arquivo := filepath.Join(dir, "teste.sql")
	sql := "--\n-- PostgreSQL database dump\n--\nCREATE TABLE reservado(id int);\n-- PostgreSQL database dump complete\n"
	if e := os.WriteFile(arquivo, []byte(sql), 0600); e != nil {
		t.Fatal(e)
	}
	abrir := func() *Servidor {
		s, e := Abrir(t.Context(), dir, admin, leitura, strings.Repeat("bc", 32))
		if e != nil {
			t.Fatal(e)
		}
		s.PastaDesktop = dir
		return s
	}
	s := abrir()
	esperar := func(r Resposta) string {
		if r.Codigo != 202 {
			t.Fatal(r)
		}
		s.grupo.Wait()
		id := r.Valor.(Operacao).ID
		op, e := s.registro(id)
		if e != nil || op.Estado != "Completed" {
			t.Fatal(e, op)
		}
		return id
	}
	id := esperar(s.ImportarBackup(arquivo))
	original, _ := s.registro(id)
	a := esperar(s.AnalisarBackup(id, studio.Limites{}))
	b := esperar(s.AnalisarBackup(id, studio.Limites{}))
	if a == b {
		t.Fatal("análise sobrescrita")
	}
	if e := s.Fechar(); e != nil {
		t.Fatal(e)
	}
	s = abrir()
	defer s.Fechar()
	atual, _ := s.registro(id)
	x, _ := json.Marshal(original)
	y, _ := json.Marshal(atual)
	if string(x) != string(y) {
		t.Fatal("diagnóstico alterado")
	}
	for _, chave := range []string{a, b} {
		var bruto []byte
		if e := s.db.QueryRow("SELECT inventario FROM analises_studio WHERE id=?", chave).Scan(&bruto); e != nil || strings.Contains(string(bruto), "reservado") {
			t.Fatal("inventário não protegido", e)
		}
		r := s.InventarioBackup(chave)
		if r.Codigo != 200 || !strings.Contains(string(r.Valor.(json.RawMessage)), "reservado") {
			t.Fatal(r)
		}
	}
	depois, e := os.ReadFile(arquivo)
	if e != nil || string(depois) != sql {
		t.Fatal("original alterado", e)
	}
}
