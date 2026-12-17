package migration

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTriagemSQL(teste *testing.T) {
	for _, sql := range []string{
		"DROP /* comentário */ TABLE usuarios", "ALTER TABLE t DROP COLUMN x", "DROP DATABASE app", "TRUNCATE TABLE dados", "drop schema s cascade",
		"DELETE FROM t", "UPDATE t SET x=1", "WITH linhas AS (DELETE FROM x RETURNING *) SELECT * FROM linhas",
		"DO $corpo$ BEGIN EXECUTE 'DROP TABLE t'; END $corpo$;", "CALL procedimento()", "CREATE TABLE t(id int); -- comentário\n DROP TABLE t", "COMANDO_DESCONHECIDO",
		"CREATE TABLE t AS SELECT minha_funcao()",
	} {
		riscos, erro := analisarSQL([]byte(sql))
		if erro != nil || len(riscos) == 0 {
			teste.Errorf("risco não identificado em %q: %v", sql, erro)
		}
	}
	for _, sql := range []string{
		"SELECT 'DROP TABLE usuarios;'",
		"/* DROP /* comentário */ TABLE x */ CREATE TABLE ok(id int)",
		"CREATE TABLE \"drop\"(x text DEFAULT 'DELETE FROM t; ''DROP SCHEMA''')",
		"CREATE TABLE t(id int); -- TRUNCATE TABLE x",
	} {
		riscos, erro := analisarSQL([]byte(sql))
		if erro != nil || len(riscos) > 0 {
			teste.Errorf("%q: %v %v", sql, riscos, erro)
		}
	}
	for _, sql := range []string{"/*", "DO $$", "SELECT '", "COMMIT;", "START TRANSACTION;", "ROLLBACK;", "SELECT pg_advisory_unlock_all()"} {
		if _, erro := analisarSQL([]byte(sql)); erro == nil {
			teste.Errorf("SQL aceito indevidamente: %q", sql)
		}
	}
}

func TestRiscoAntesDaExecucao(teste *testing.T) {
	motor, sessao, plano := prepararMotor(teste)
	if erro := os.WriteFile(plano[2].ArquivoUp, []byte("DROP TABLE usuarios"), 0600); erro != nil {
		teste.Fatal(erro)
	}
	var aviso string
	motor.Seguranca.Avisar = func(texto string) { aviso = texto }
	if _, erro := motor.Executar(teste.Context(), Operacao{}); erro == nil || len(sessao.executadas) > 0 || !strings.Contains(aviso, plano[2].Versao) || !strings.Contains(aviso, "DROP TABLE") {
		teste.Fatal(aviso, erro)
	}
	op := Operacao{Confirmar: func(context.Context, int) error { return nil }}
	motor.Seguranca.Bloquear = true
	if _, erro := motor.Executar(teste.Context(), op); erro == nil || len(sessao.executadas) > 0 {
		teste.Fatal("bloqueio ignorado")
	}
	motor.Seguranca.Bloquear = false
	if total, erro := motor.Executar(teste.Context(), op); erro != nil || total != 3 {
		teste.Fatal(total, erro)
	}
	motor.Seguranca.ConfirmarSempre = true
	if _, erro := motor.Executar(teste.Context(), Operacao{Limite: 1}); erro == nil {
		teste.Fatal("confirmação obrigatória ignorada")
	}
}

func TestConsistenciaDoHistorico(teste *testing.T) {
	motor, _, plano := prepararMotor(teste)
	primeiro, segundo := registroTeste(plano[0]), registroTeste(plano[1])
	verificar := func(trecho string, registros ...Registro) {
		teste.Helper()
		erro := Validar(teste.Context(), motor.Diretorio, registros, false).Erro()
		if erro == nil || !strings.Contains(erro.Error(), trecho) {
			teste.Fatalf("%s: %v", trecho, erro)
		}
	}
	verificar("fora de ordem", segundo)
	verificar("duplicada", primeiro, primeiro)
	segundo.AplicadaEm = time.Unix(0, 0)
	verificar("ordem de aplicação", primeiro, segundo)
	segundo.Inicio = time.Time{}
	verificar("incompleto", primeiro, segundo)
	primeiro.Origem = "desconhecida"
	verificar("incompatível", primeiro)
	if resumo, erro := motor.Validar(teste.Context(), true); erro == nil || resumo.Pendentes != 3 {
		teste.Fatal(resumo, erro)
	}
}

func TestBaseline(teste *testing.T) {
	motor, sessao, plano := prepararMotor(teste)
	pedido := Pedido{Baseline: true, Versao: plano[1].Versao}
	ctx := teste.Context()
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("baseline sem confirmação")
	}
	pedido.Confirmar = func(context.Context, string) error { return nil }
	if total, erro := motor.Ajustar(ctx, pedido); erro != nil || total != 2 || len(sessao.executadas) > 0 || len(sessao.ajustes) != 2 {
		teste.Fatal(total, erro)
	}
	for i, ajuste := range sessao.ajustes {
		if ajuste.Origem != "baseline" || ajuste.Etapa.Checksum != plano[i].Checksum || ajuste.Etapa.ChecksumDown != plano[i].ChecksumDown {
			teste.Fatal(ajuste)
		}
	}
	pedido.Versao = "19990101000000"
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("versão inexistente")
	}
	pedido.Versao = ""
	sessao.registros = []Registro{registroTeste(plano[0])}
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("baseline repetido")
	}
}

func TestRecuperacao(teste *testing.T) {
	motor, sessao, plano := prepararMotor(teste)
	ctx := teste.Context()
	registro := registroTeste(plano[0])
	registro.Sucesso = false
	registro.Estado = Incompleta
	registro.Direcao = "UP"
	registro.Motivo = "falha SQL"
	sessao.registros = []Registro{registro}
	for _, reverter := range []bool{false, true} {
		if _, erro := motor.Executar(ctx, Operacao{Reverter: reverter}); erro == nil || !strings.Contains(erro.Error(), "falha SQL") {
			teste.Fatal(erro)
		}
	}
	pedido := Pedido{Confirmar: func(context.Context, string) error { return nil }}
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("repair sem destino")
	}
	pedido.Destino = Aplicada
	pedido.Versao = "19990101000000"
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("repair de versão inexistente")
	}
	pedido.Versao = ""
	outro := registroTeste(plano[1])
	outro.Sucesso = false
	outro.Estado = Incompleta
	outro.Direcao = "DOWN"
	sessao.registros = append(sessao.registros, outro)
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil {
		teste.Fatal("repair ambíguo")
	}
	sessao.registros = sessao.registros[:1]
	pedido.Confirmar = func(context.Context, string) error { return errors.New("recusado") }
	if _, erro := motor.Ajustar(ctx, pedido); erro == nil || len(sessao.ajustes) != 0 {
		teste.Fatal("recusa ignorada")
	}
	pedido.Confirmar = func(context.Context, string) error { return nil }
	if total, erro := motor.Ajustar(ctx, pedido); erro != nil || total != 1 || sessao.ajustes[0].Anterior != Incompleta {
		teste.Fatal(total, erro)
	}
	sessao.registros[0] = registroTeste(plano[0])
	pedido.Versao = registro.Versao
	if total, erro := motor.Ajustar(ctx, pedido); erro != nil || total != 0 {
		teste.Fatal(total, erro)
	}
	pedido.Destino = Pendente
	if total, erro := motor.Ajustar(ctx, pedido); erro != nil || total != 1 {
		teste.Fatal(total, erro)
	}
	sessao.registros = nil
	if total, erro := motor.Ajustar(ctx, pedido); erro != nil || total != 0 || len(sessao.executadas) != 0 || len(sessao.ajustes) != 2 {
		teste.Fatal(total, erro)
	}
}
