// Package vigia mira desde afuera que el hub responda. Lo corre el agent de
// otra máquina (el de Proxmox, con --vigilar): si se cae la VM del hub, el
// hub se cae con ella y no puede avisar nada, así que avisa el vigía, por
// Telegram, cuando deja de responder y cuando vuelve.
package vigia

import (
	"context"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Vigia pregunta por URL cada Every. Después de Fails fallas seguidas
// avisa la caída, y con la primera respuesta después avisa la vuelta, con
// cuánto estuvo caído.
type Vigia struct {
	URL    string
	Every  time.Duration
	Fails  int
	Check  func(ctx context.Context) error              // pregunta una vez
	Send   func(ctx context.Context, text string) error // avisa
	Logger *slog.Logger

	fails  int
	down   bool
	since  time.Time // la primera falla de la tanda
	lastEr string
}

// New arma un vigía que pregunta por GET a url. dial, si no está vacío, es
// la dirección (ip:puerto) a la que conecta en lugar de la que da el DNS:
// en Proxmox el dominio del hub resuelve a 127.0.0.1. El certificado se
// sigue validando contra el nombre de la URL.
func New(url, dial string, send func(ctx context.Context, text string) error, logger *slog.Logger) *Vigia {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if dial != "" {
		d := &net.Dialer{Timeout: 10 * time.Second}
		tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, dial)
		}
	}
	client := &http.Client{Transport: tr, Timeout: 20 * time.Second}
	v := &Vigia{URL: url, Every: time.Minute, Fails: 3, Send: send, Logger: logger}
	v.Check = func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		// Un 502 o 503 es Caddy diciendo que el hub no está.
		if resp.StatusCode >= 500 {
			return fmt.Errorf("answered %s", resp.Status)
		}
		return nil
	}
	return v
}

// Run pregunta hasta que se cancele ctx.
func (v *Vigia) Run(ctx context.Context) {
	t := time.NewTicker(v.Every)
	defer t.Stop()
	for {
		v.Step(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Step pregunta una vez y avisa si cambió algo.
func (v *Vigia) Step(ctx context.Context, now time.Time) {
	err := v.Check(ctx)
	if err == nil {
		if v.down {
			v.send(ctx, fmt.Sprintf(i18n.T("✅ The Maestro hub is answering again, after %s without responding.", "✅ El hub de Maestro volvió a responder, después de %s sin respuesta."), duracion(now.Sub(v.since))))
		}
		v.fails, v.down = 0, false
		return
	}
	if v.fails == 0 {
		v.since = now
	}
	v.fails++
	v.lastEr = err.Error()
	if v.Logger != nil {
		v.Logger.Warn("watchdog: the hub is not answering", "url", v.URL, "fallas", v.fails, "err", err)
	}
	if !v.down && v.fails >= v.Fails {
		v.down = true
		v.send(ctx, fmt.Sprintf(i18n.T("🔴 The Maestro hub has not answered for %s (%s): %s. If the VM went down, no other alerts will arrive.", "🔴 El hub de Maestro no responde desde hace %s (%s): %s. Si se cayó la VM, no llegan otros avisos."), duracion(now.Sub(v.since)+v.Every), v.URL, v.lastEr))
	}
}

func (v *Vigia) send(ctx context.Context, text string) {
	if err := v.Send(ctx, text); err != nil && v.Logger != nil {
		v.Logger.Error("watchdog: could not send the alert", "err", err)
	}
}

// duracion escribe d en minutos u horas, redondeado.
func duracion(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return i18n.T("1 minute", "1 minuto")
	case d < 2*time.Hour:
		return fmt.Sprintf(i18n.T("%d minutes", "%d minutos"), int(d.Round(time.Minute)/time.Minute))
	default:
		return fmt.Sprintf(i18n.T("%.1f hours", "%.1f horas"), d.Hours())
	}
}
