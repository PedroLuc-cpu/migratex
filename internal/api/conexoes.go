package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"net"

	"net/url"
	"regexp"
	"strconv"
	"time"
)

type Perfil struct {
	Nome, Descricao, Host, Banco, Usuario, Esquema, SSL, Papel, Ambiente string
	Porta                                                                int
}
type Conexao struct {
	Perfil
	ID, Estado, Versao, Teste string
}

func (c Conexao) valida() bool {
	simples := regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_-]{0,62}$")
	host := regexp.MustCompile("^[a-zA-Z0-9.-]+$")
	return simples.MatchString(c.Nome) && simples.MatchString(c.Usuario) && simples.MatchString(c.Banco) && simples.MatchString(c.Esquema) && (host.MatchString(c.Host) || net.ParseIP(c.Host) != nil) && c.Porta > 0 && c.Porta <= 65535 && (c.SSL == "verify-full" || c.SSL == "disable" && net.ParseIP(c.Host).IsLoopback()) && (c.Papel == "Origem" || c.Papel == "Destino" || c.Papel == "Ambos")
}
func (s *Servidor) buscar(id string) (Conexao, string, error) {
	var c Conexao
	var ficha, segredo []byte
	if s.db.QueryRow("SELECT ficha,segredo FROM conexoes WHERE id=?", id).Scan(&ficha, &segredo) != nil || json.Unmarshal(ficha, &c) != nil {
		return c, "", errors.New("conexão indisponível")
	}
	senha, erro := s.cofre.Open(nil, nil, segredo, []byte(id))
	return c, string(senha), erro
}
func (c Conexao) url(senha string) string {
	u := url.URL{Scheme: "postgres", User: url.UserPassword(c.Usuario, senha), Host: net.JoinHostPort(c.Host, strconv.Itoa(c.Porta)), Path: "/" + c.Banco, RawQuery: "sslmode=" + c.SSL}
	return u.String()
}
func (s *Servidor) Conexoes() Resposta {
	linhas, erro := s.db.Query("SELECT ficha FROM conexoes ORDER BY nome")
	if erro != nil {
		return recusar(500, "Falha ao consultar conexões")
	}
	defer linhas.Close()
	lista := []Conexao{}
	for linhas.Next() {
		var dados []byte
		var c Conexao
		if linhas.Scan(&dados) != nil || json.Unmarshal(dados, &c) != nil {
			return recusar(500, "Cadastro inválido")
		}
		lista = append(lista, c)
	}
	return sucesso(lista)
}
func (s *Servidor) reservar() bool {
	select {
	case s.ocupado <- struct{}{}:
		return true
	default:
		return false
	}
}
func (s *Servidor) liberar() { <-s.ocupado }
func (s *Servidor) alterar(acao, id, consulta string, args ...any) bool {
	tx, erro := s.db.Begin()
	if erro != nil {
		return false
	}
	defer tx.Rollback()
	resultado, erro := tx.Exec(consulta, args...)
	if erro != nil {
		return false
	}
	n, erro := resultado.RowsAffected()
	if erro != nil || n != 1 {
		return false
	}
	_, erro = tx.Exec("INSERT INTO auditoria(acao,alvo) VALUES(?,?)", acao, id)
	return erro == nil && tx.Commit() == nil
}
func (s *Servidor) GravarConexao(codigo string, entrada EntradaConexao) Resposta {
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	c := Conexao{Perfil: entrada.Perfil, ID: codigo, Estado: "Não testada"}
	if !c.valida() {
		return recusar(400, "Confira nomes, porta e TLS. Sem TLS apenas em IP de loopback.")
	}
	acao := "Criar conexão"
	if c.ID == "" {
		c.ID = rand.Text()
	} else {
		anterior, senha, erro := s.buscar(c.ID)
		if erro != nil {
			return recusar(404, "Conexão ausente")
		}
		if entrada.Senha == "" && anterior.Host == c.Host && anterior.Porta == c.Porta && anterior.Usuario == c.Usuario && anterior.SSL == c.SSL {
			entrada.Senha = senha
		}
		acao = "Editar conexão"
	}
	if entrada.Senha == "" {
		return recusar(400, "Informe a senha para este servidor")
	}
	ficha, _ := json.Marshal(c)
	if !s.alterar(acao, c.ID, "INSERT INTO conexoes VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET nome=excluded.nome,ficha=excluded.ficha,segredo=excluded.segredo", c.ID, c.Nome, ficha, s.cofre.Seal(nil, nil, []byte(entrada.Senha), []byte(c.ID))) {
		return recusar(409, "Conflito no cadastro de conexão")
	}
	return sucesso(c)
}
func (s *Servidor) ExcluirConexao(codigo, confirmacao string) Resposta {
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	id := codigo
	if !s.alterar("Excluir conexão", id, "DELETE FROM conexoes WHERE id=? AND nome=? COLLATE BINARY", id, confirmacao) {
		return recusar(409, "Confirme o nome da conexão")
	}
	return sucesso(true)
}
func (s *Servidor) TestarConexao(contexto context.Context, codigo string) Resposta {
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	c, senha, erro := s.buscar(codigo)
	if erro != nil {
		return recusar(404, "Conexão ausente")
	}
	ctx, fim := context.WithTimeout(contexto, 6*time.Second)
	defer fim()
	c.Estado = "Falha"
	c.Versao = ""
	c.Teste = time.Now().UTC().Format(time.RFC3339)
	banco, erro := pgx.Connect(ctx, c.url(senha))
	if erro == nil {
		defer banco.Close(ctx)
		if banco.QueryRow(ctx, "SHOW server_version").Scan(&c.Versao) == nil {
			c.Estado = "Disponível"
		}
	}
	ficha, _ := json.Marshal(c)
	if !s.alterar("Testar conexão · "+c.Estado, c.ID, "UPDATE conexoes SET ficha=? WHERE id=?", ficha, c.ID) {
		return recusar(500, "Erro ao persistir teste")
	}
	return sucesso(c)
}
func (s *Servidor) Auditoria() Resposta {
	linhas, erro := s.db.Query("SELECT data,acao,alvo FROM auditoria ORDER BY rowid DESC LIMIT 200")
	if erro != nil {
		return recusar(500, "Auditoria indisponível")
	}
	defer linhas.Close()
	lista := [][3]string{}
	for linhas.Next() {
		var item [3]string
		if linhas.Scan(&item[0], &item[1], &item[2]) != nil {
			return recusar(500, "Erro de leitura")
		}
		lista = append(lista, item)
	}
	return sucesso(lista)
}
