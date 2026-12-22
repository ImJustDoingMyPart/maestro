package hub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
)

func TestFailLimiter(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := newFailLimiter(3, 10*time.Minute)
	l.now = func() time.Time { return now }

	for i := range 3 {
		if ok, _ := l.Reserve("a"); !ok {
			t.Fatalf("frenada después de %d intentos", i)
		}
		now = now.Add(time.Minute)
	}
	ok, wait := l.Reserve("a")
	if ok || wait != 7*time.Minute {
		t.Fatalf("Reserve = %v %v, quería false 7m (el primer intento sale a los 10 min)", ok, wait)
	}
	if ok, _ := l.Reserve("b"); !ok {
		t.Error("otra IP no tiene que quedar frenada")
	}
	l.Release("b")
	now = now.Add(7 * time.Minute)
	if ok, _ := l.Reserve("a"); !ok {
		t.Error("con el primer intento fuera de la ventana ya no está frenada")
	}
	if ok, _ := l.Reserve("a"); ok {
		t.Error("ese intento la vuelve a frenar")
	}
	l.Release("a")
	if ok, _ := l.Reserve("a"); !ok {
		t.Error("Release tiene que devolver el intento")
	}
	l.Reset("a")
	if len(l.fails) != 0 {
		t.Error("Reset tiene que borrar la cuenta")
	}
}

// TestLoginSimultaneo: los pedidos a la vez también cuentan para el límite.
func TestLoginSimultaneo(t *testing.T) {
	srv := testServer(t, Snapshot{})
	codes := make(chan int, 16)
	for range cap(codes) {
		go func() {
			res, err := http.PostForm(srv.URL+"/login", url.Values{"username": {"admin"}, "password": {"mala"}})
			if err != nil {
				codes <- 0
				return
			}
			res.Body.Close()
			codes <- res.StatusCode
		}()
	}
	got := map[int]int{}
	for range cap(codes) {
		got[<-codes]++
	}
	if got[http.StatusUnauthorized] != loginMaxFails || got[http.StatusTooManyRequests] != cap(codes)-loginMaxFails {
		t.Errorf("respuestas = %v, quería %d 401 y el resto 429", got, loginMaxFails)
	}
}

func TestClientIP(t *testing.T) {
	px, err := parseProxies([]string{"172.18.0.5", "10.9.0.0/16", "caddy"})
	if err != nil {
		t.Fatal(err)
	}
	px.lookup = func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "caddy" {
			return []netip.Addr{netip.MustParseAddr("172.18.0.9")}, nil
		}
		return nil, errors.New("no existe")
	}
	for _, c := range []struct {
		px                proxies
		remote, xff, want string
	}{
		{px, "10.0.0.2:5555", "", "10.0.0.2"},
		{px, "172.18.0.5:443", "203.0.113.7", "203.0.113.7"},
		{px, "172.18.0.5:443", "1.2.3.4, 203.0.113.7", "203.0.113.7"}, // lo que manda el cliente queda antes
		{px, "10.9.3.4:443", "203.0.113.7", "203.0.113.7"},            // dentro del rango
		{px, "172.18.0.9:443", "203.0.113.7", "203.0.113.7"},          // el nombre resuelto
		{px, "[::ffff:172.18.0.5]:443", "203.0.113.7", "203.0.113.7"}, // IPv4 dentro de IPv6
		{px, "[::1]:80", "", "::1"},
		// Otro contenedor de la red: el header que manda no cuenta.
		{px, "172.18.0.6:443", "203.0.113.7", "172.18.0.6"},
		// Sin --trusted-proxy, nunca cuenta.
		{proxies{}, "172.18.0.5:443", "203.0.113.7", "172.18.0.5"},
	} {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := c.px.clientIP(r); got != c.want {
			t.Errorf("clientIP(%q, %q) = %q, quería %q", c.remote, c.xff, got, c.want)
		}
	}
}

func TestParseProxiesInvalido(t *testing.T) {
	for _, v := range []string{"caddy;rm", "10.0.0.0/99", "-caddy", "a b"} {
		if _, err := parseProxies([]string{v}); err == nil {
			t.Errorf("parseProxies(%q) aceptado", v)
		}
	}
}

// Sin proxy de confianza, cambiar X-Forwarded-For en cada intento no
// esquiva el límite.
func TestLoginNoSeEsquivaConXFF(t *testing.T) {
	srv := testServer(t, Snapshot{Services: []catalog.Service{}})
	c := client(t)
	for i := 0; i <= loginMaxFails; i++ {
		req, _ := http.NewRequest("POST", srv.URL+"/login", strings.NewReader("username=admin&password=mala"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		want := http.StatusUnauthorized
		if i == loginMaxFails {
			want = http.StatusTooManyRequests
		}
		if res.StatusCode != want {
			t.Fatalf("intento %d = %d, quería %d", i+1, res.StatusCode, want)
		}
	}
}

func TestLoginFrenaDespuesDeDiezFallas(t *testing.T) {
	srv := testServer(t, Snapshot{Services: []catalog.Service{}})
	c := client(t)
	bad := url.Values{"username": {"admin"}, "password": {"mala"}}
	for i := 0; i < loginMaxFails; i++ {
		res := postForm(t, c, srv.URL+"/login", bad, srv.URL)
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("intento %d = %d, quería 401", i+1, res.StatusCode)
		}
	}
	// Frenado: ni la contraseña buena entra hasta que pase la ventana.
	res := postForm(t, c, srv.URL+"/login", url.Values{"username": {"admin"}, "password": {"una-contraseña-larga"}}, srv.URL)
	b := body(t, res)
	if res.StatusCode != http.StatusTooManyRequests || !strings.Contains(b, "Demasiados intentos") || res.Header.Get("Retry-After") == "" {
		t.Fatalf("después de %d fallas = %d (Retry-After %q)", loginMaxFails, res.StatusCode, res.Header.Get("Retry-After"))
	}
}
