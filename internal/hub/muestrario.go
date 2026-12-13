package hub

import (
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"net/http"
	"time"
)

// El muestrario (/muestrario) junta en una página cada pieza de la
// interfaz con datos inventados, en claro y en oscuro: ahí se ve si algo
// se salió de su familia (criterio en PLAN.md, "Coherencia visual") y se
// aprueba la estética de una vez. Lo dibuja web/src/app/Muestrario.svelte
// con sus propios datos; el hub solo sirve el shell.
func (s *server) muestrarioPage(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusOK, pageData{Title: i18n.T("Gallery", "Muestrario")})
}

// muestraNotifs son las notificaciones de ejemplo: las de los avisos del
// demo.
func muestraNotifs() apiNotifications {
	at := time.Date(2026, 11, 13, 21, 5, 0, 0, time.UTC)
	n := func(id string, lv State, icon, title, detail string, ago time.Duration, unread bool) apiNotification {
		return apiNotification{ID: id, Level: lv, Icon: icon, Title: title, Detail: detail, Href: "/muestrario", At: rfc3339(at.Add(-ago)), Unread: unread}
	}
	return apiNotifications{
		Now: at.UnixMilli(), Unread: 3, Level: StateDown,
		Active: []apiNotification{
			n("a1", StateDown, "thermostat", i18n.T("High temperature on pve", "Temperatura alta en pve"), "coretemp · Package id 0: 91 °C", 3*time.Minute, true),
			n("a2", StateDegraded, "hard_drive", i18n.T("Low disk space on vm", "Poco espacio en vm"), i18n.T("/mnt/archivos: 91 % used, 82 GB left", "/mnt/archivos: 91 % usado, quedan 82 GB"), time.Hour, false),
		},
		Items: []apiNotification{
			n("s1", StateDown, "deployed_code", i18n.T("Immich stopped responding", "Immich dejó de responder"), "check http: timeout", 12*time.Minute, true),
			n("s2", StateUp, "deployed_code", i18n.T("Jellyfin is working again", "Jellyfin volvió a funcionar"), "", 2*time.Hour, true),
			n("a3", StateUp, "memory_alt", i18n.T("High memory on pve: resolved", "Memoria alta en pve: resuelta"), i18n.T("14.2 GB of 15.5 GB (92 %)", "14,2 GB de 15,5 GB (92 %)"), 26*time.Hour, false),
		},
	}
}
