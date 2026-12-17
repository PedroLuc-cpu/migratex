package upgradeweb

import (
	"net/http/httptest"
	"testing"
)

func TestAcessoLocal(t *testing.T) {
	h := new(painel).rotas("127.0.0.1:8787", "teste", []string{"origem"})
	for _, caso := range []struct {
		rota, token, origem string
		codigo              int
	}{{"/", "", "", 200}, {"/painel.js", "", "", 200}, {"/api/upgrades/profiles", "", "", 401}, {"/api/upgrades/profiles", "Bearer teste", "", 200}, {"/api/upgrades/profiles", "Bearer teste", "http://externo", 403}} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8787"+caso.rota, nil)
		r.Header.Set("Authorization", caso.token)
		r.Header.Set("Origin", caso.origem)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != caso.codigo {
			t.Fatal(caso, w.Code)
		}
	}
}
