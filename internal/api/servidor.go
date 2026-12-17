package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Servidor struct {
	projeto      string
	projetoMu    sync.RWMutex
	Notificar    func(Operacao)
	PastaDesktop string

	ctx           context.Context
	db            *sql.DB
	cofre         cipher.AEAD
	admin, leitor string
	grupo         sync.WaitGroup
	ocupado       chan struct{}
	mu            sync.Mutex
	janela        time.Time
	falhas        int
	emExecucao    string
	interromper   context.CancelFunc
}

func Abrir(ctx context.Context, pasta, admin, leitor, chave string) (*Servidor, error) {
	bytes, erro := hex.DecodeString(chave)
	if erro != nil || len(bytes) != 32 || len(admin) < 32 || leitor != "" && (len(leitor) < 32 || leitor == admin) {
		return nil, errors.New("defina MIGRATEX_KEY (64 dígitos hexadecimais) e tokens distintos com pelo menos 32 caracteres")
	}
	if erro = os.MkdirAll(pasta, 0700); erro != nil {
		return nil, erro
	}
	bloco, erro := aes.NewCipher(bytes)
	if erro != nil {
		return nil, erro
	}
	cofre, erro := cipher.NewGCMWithRandomNonce(bloco)
	if erro != nil {
		return nil, erro
	}
	db, erro := sql.Open("sqlite", filepath.Join(pasta, "console.db"))
	if erro != nil {
		return nil, erro
	}
	db.SetMaxOpenConns(1)
	var versao int
	var integridade string
	if db.QueryRow("PRAGMA quick_check").Scan(&integridade) != nil || integridade != "ok" || db.QueryRow("PRAGMA user_version").Scan(&versao) != nil || versao > 1 {
		db.Close()
		return nil, errors.New("base local danificada ou incompatível. Preserve os arquivos antes de restaurar")
	}
	if versao == 0 {
		_, erro = db.Exec(`BEGIN IMMEDIATE;
CREATE TABLE IF NOT EXISTS conexoes(id TEXT PRIMARY KEY, nome TEXT UNIQUE COLLATE NOCASE, ficha BLOB NOT NULL, segredo BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS operacoes(id TEXT PRIMARY KEY,registro BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS auditoria(data TEXT DEFAULT CURRENT_TIMESTAMP,acao TEXT,alvo TEXT);
CREATE TABLE IF NOT EXISTS controle(id INTEGER PRIMARY KEY,valor BLOB);
PRAGMA user_version=1;COMMIT;`)
	}
	if erro != nil {
		db.Close()
		return nil, erro
	}
	_, erro = db.Exec("INSERT OR IGNORE INTO controle VALUES(1,?)", cofre.Seal(nil, nil, []byte("MigrateX"), nil))
	var teste []byte
	if erro == nil {
		erro = db.QueryRow("SELECT valor FROM controle WHERE id=1").Scan(&teste)
	}
	if erro == nil {
		_, erro = cofre.Open(nil, nil, teste, nil)
	}
	if erro != nil {
		db.Close()
		return nil, errors.New("não foi possível abrir o cofre com esta chave")
	}
	s := &Servidor{ctx: ctx, db: db, admin: admin, leitor: leitor, cofre: cofre, ocupado: make(chan struct{}, 1)}
	if erro = s.recuperar(); erro != nil {
		db.Close()
		return nil, erro
	}
	return s, nil
}
func (s *Servidor) arquivo(nome string) string {
	s.projetoMu.RLock()
	defer s.projetoMu.RUnlock()
	return filepath.Join(s.projeto, nome)
}
func (s *Servidor) SelecionarProjeto(pasta string) bool {
	if !s.reservar() {
		return false
	}
	defer s.liberar()
	s.projetoMu.Lock()
	defer s.projetoMu.Unlock()
	s.projeto = pasta
	return true
}
func (s *Servidor) Ocupado() bool { return len(s.ocupado) != 0 }
func (s *Servidor) Fechar() error { s.grupo.Wait(); return s.db.Close() }
func responder(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func falhar(w http.ResponseWriter, c int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	json.NewEncoder(w).Encode(map[string]string{"erro": msg})
}
func ler(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		falhar(w, 400, "Dados inválidos")
		return false
	}
	return true
}
func (s *Servidor) proteger(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token := r.Header.Get("Authorization")
		admin := subtle.ConstantTimeCompare([]byte(token), []byte("Bearer "+s.admin)) == 1
		leitor := s.leitor != "" && subtle.ConstantTimeCompare([]byte(token), []byte("Bearer "+s.leitor)) == 1
		if !admin && !leitor {
			s.mu.Lock()
			defer s.mu.Unlock()
			if time.Since(s.janela) > time.Minute {
				s.janela = time.Now()
				s.falhas = 0
			}
			s.falhas++
			if s.falhas > 20 {
				falhar(w, 429, "Muitas tentativas")
				return
			}
			falhar(w, 401, "Token inválido")
			return
		}
		if !admin && (r.Method != "GET" || strings.HasPrefix(r.URL.Path, "/api/audit") || strings.HasPrefix(r.URL.Path, "/api/databases/")) {
			falhar(w, 403, "Requer acesso administrativo")
			return
		}
		if r.URL.Path == "/api/session" {
			responder(w, map[string]bool{"admin": admin})
			return
		}
		h.ServeHTTP(w, r)
	})
}
func (s *Servidor) Rotas(dist string) http.Handler {
	r := chi.NewRouter()
	r.Route("/api", func(a chi.Router) {
		a.Use(s.proteger)
		a.Get("/dashboard/summary", s.resumo)
		a.Get("/connections", s.listar)
		a.Post("/connections", s.gravar)
		a.Put("/connections/{id}", s.gravar)
		a.Delete("/connections/{id}", s.excluir)
		a.Post("/connections/{id}/test", s.testar)
		a.Get("/databases/{id}", s.catalogo)
		a.Get("/operations", s.listarOperacoes)
		a.Get("/operations/{id}", s.detalhe)
		a.Get("/operations/{id}/events", s.eventos)
		a.Post("/operations/{id}/cancel", s.cancelar)
		a.Post("/operations", s.iniciar)
		a.Get("/audit", s.auditoria)
		a.Get("/migrations", s.migracoes)
		a.Post("/migrations", s.criar)
		a.Get("/upgrades", s.atualizacoes)
		a.NotFound(func(w http.ResponseWriter, r *http.Request) { falhar(w, 404, "Recurso não encontrado") })
	})
	r.Handle("/assets/*", http.FileServer(http.Dir(dist)))
	r.Get("/*", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, filepath.Join(dist, "index.html")) })
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if q.Host != "127.0.0.1:8790" || q.Header.Get("Origin") != "" && q.Header.Get("Origin") != "http://"+q.Host {
			falhar(w, 403, "Origem recusada")
			return
		}
		r.ServeHTTP(w, q)
	})
}

func (s *Servidor) Projeto() string { return s.arquivo("") }
