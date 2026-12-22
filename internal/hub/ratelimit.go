package hub

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

// failLimiter cuenta intentos fallidos por clave (la IP del cliente) en
// una ventana corrida. Con max fallas dentro de window, la clave queda
// frenada hasta que la más vieja salga de la ventana. Un intento bueno
// borra la cuenta de su clave.
//
// Es para el login: el costo de argon2id ya frena cada intento, y esto
// pone un techo a cuántos puede probar una misma IP. Vive en memoria: al
// reiniciar el hub la cuenta empieza de cero, que para un panel de una
// sola casa alcanza.
type failLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	fails  map[string][]time.Time
}

// maxLimiterKeys es el tope de claves en memoria. Pasado, se tiran las
// que no tienen fallas dentro de la ventana; si siguen siendo demasiadas,
// todas (un ataque desde miles de IPs no tiene que llenar la memoria).
const maxLimiterKeys = 10000

func newFailLimiter(max int, window time.Duration) *failLimiter {
	return &failLimiter{max: max, window: window, now: time.Now, fails: map[string][]time.Time{}}
}

// Reserve anota un intento de key como si hubiera fallado, salvo que ya
// esté frenada: entonces devuelve false y cuánto falta. Mirar y anotar es un
// solo paso, para que los pedidos simultáneos también cuenten. Un intento
// bueno se borra con Reset; uno que no llegó a verificarse, con Release.
func (l *failLimiter) Reserve(key string) (ok bool, wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	f := l.recent(key, now)
	if len(f) >= l.max {
		return false, f[0].Add(l.window).Sub(now)
	}
	if len(l.fails) >= maxLimiterKeys {
		for k := range l.fails {
			l.recent(k, now)
		}
		if len(l.fails) >= maxLimiterKeys {
			clear(l.fails)
		}
	}
	l.fails[key] = append(l.recent(key, now), now)
	return true, 0
}

// Release saca el último intento anotado de key.
func (l *failLimiter) Release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f := l.fails[key]; len(f) > 1 {
		l.fails[key] = f[:len(f)-1]
	} else {
		delete(l.fails, key)
	}
}

// Reset borra la cuenta de key (después de un intento bueno).
func (l *failLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

// recent deja en el mapa solo las fallas de key dentro de la ventana y las
// devuelve. Con l.mu tomado.
func (l *failLimiter) recent(key string, now time.Time) []time.Time {
	f := l.fails[key]
	i := 0
	for i < len(f) && now.Sub(f[i]) >= l.window {
		i++
	}
	f = f[i:]
	if len(f) == 0 {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = f
	return f
}

// proxies son las direcciones de las que se cree el X-Forwarded-For (el
// flag --trusted-proxy): IPs, rangos CIDR o nombres de host. Sin ninguna,
// el header no cuenta. Un nombre se resuelve en cada pedido que lo
// necesita, que es solo el login: en Docker, la IP de "caddy" cambia
// cuando se recrea el contenedor.
type proxies struct {
	prefixes []netip.Prefix
	hosts    []string
	lookup   func(ctx context.Context, host string) ([]netip.Addr, error)
}

var hostnameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)

// parseProxies lee la lista de --trusted-proxy.
func parseProxies(list []string) (proxies, error) {
	p := proxies{lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}}
	for _, v := range list {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if pre, err := netip.ParsePrefix(v); err == nil {
			p.prefixes = append(p.prefixes, pre.Masked())
		} else if a, err := netip.ParseAddr(v); err == nil {
			p.prefixes = append(p.prefixes, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		} else if hostnameRe.MatchString(v) {
			p.hosts = append(p.hosts, v)
		} else {
			return proxies{}, fmt.Errorf("--trusted-proxy: %q is not an IP, a CIDR range or a host name", v)
		}
	}
	return p, nil
}

// trusts dice si a es uno de los proxies.
func (p proxies) trusts(ctx context.Context, a netip.Addr) bool {
	a = a.Unmap()
	for _, pre := range p.prefixes {
		if pre.Contains(a) {
			return true
		}
	}
	if len(p.hosts) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, h := range p.hosts {
		addrs, err := p.lookup(ctx, h)
		if err != nil {
			continue
		}
		for _, b := range addrs {
			if b.Unmap() == a {
				return true
			}
		}
	}
	return false
}

// clientIP es la IP de quien hace el pedido. Si la conexión viene de un
// proxy de confianza (Caddy), la del cliente es la última de
// X-Forwarded-For: Caddy la agrega al final, así que lo que mande el
// cliente en ese header queda antes y no sirve para cambiar de clave. Si
// viene de cualquier otro lado, el header no cuenta: si no, otro
// contenedor de la misma red podría inventarse una IP por intento y
// esquivar el límite de logins.
func (p proxies) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return host
	}
	remote, err := netip.ParseAddr(host)
	if err != nil || !p.trusts(r.Context(), remote) {
		return host
	}
	parts := strings.Split(xff, ",")
	if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
		return ip
	}
	return host
}
