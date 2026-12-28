package hub

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// "Pedir arreglo": Maestro no llama a ningún agente. Arma el pedido y la
// persona lo pega en el suyo, donde lo puede cambiar antes de mandarlo. Lo que
// vale para todos los pedidos va en mcp_instructions, en maestro.yaml.

// askFor es el pedido para los servicios de ids que andan mal, todos de un
// mismo stack. Vacío si no hay qué pedir: el MCP está apagado, ninguno anda
// mal, ya hay una propuesta abierta o el stack es el propio Maestro. No lleva
// motivos ni logs: el agente los lee, censurados, en el informe.
func (s *server) askFor(ctx context.Context, host, project string, ids []string) string {
	if s.props == nil || s.mcpToken == "" || host == "" || project == "" || ownStack(s.poller.Snapshot(), host, project) {
		return ""
	}
	snap := s.poller.Snapshot()
	var bad []string
	for _, id := range ids {
		if _, ok := findService(snap, id); !ok || slices.Contains(bad, id) {
			continue
		}
		if st := State(s.mon.Status(id).State); st == StateDown || st == StateDegraded {
			bad = append(bad, id)
		}
	}
	if len(bad) == 0 {
		return ""
	}
	ps, err := s.props.store.Proposals(ctx, host, project, proposalsLimit)
	if err != nil {
		s.logger.Error("reading proposals", "err", err)
		return ""
	}
	if slices.ContainsFunc(ps, func(p store.Proposal) bool { return p.State.Open() }) {
		return ""
	}
	text := fmt.Sprintf(i18n.T(
		"Use the Maestro MCP server to fix %s (host %s). Read the report, find the cause and send a proposal with the smallest change that fixes it. If the report does not show the cause, tell me what is missing instead of guessing.",
		"Usá el MCP de Maestro para arreglar %s (host %s). Leé el informe, buscá la causa y mandá una propuesta con el cambio más chico que la resuelva. Si el informe no muestra la causa, decime qué falta en vez de adivinar."),
		strings.Join(bad, ", "), host)
	if note := askNote(ps); note != "" {
		text += "\n\n" + note
	}
	return text
}

// askNote cuenta cómo terminó el último intento reciente. ps va de la más
// nueva a la más vieja.
func askNote(ps []store.Proposal) string {
	if len(ps) == 0 {
		return ""
	}
	p := slices.MaxFunc(ps, func(a, b store.Proposal) int { return a.Changed.Compare(b.Changed) })
	if time.Since(p.Changed) > standingSpan {
		return ""
	}
	var t string
	switch {
	case p.State == store.ProposalRejected && p.Detail != "":
		t = i18n.T("I rejected proposal #%d: my answer is in the report. Look for another fix.", "Rechacé la propuesta #%d: mi respuesta está en el informe. Buscá otra solución.")
	case p.State == store.ProposalRejected:
		t = i18n.T("I rejected proposal #%d. Look for another fix.", "Rechacé la propuesta #%d. Buscá otra solución.")
	case p.State == store.ProposalReverted:
		t = i18n.T("Proposal #%d was applied and I undid it. Look for another fix.", "La propuesta #%d se aplicó y volví atrás. Buscá otra solución.")
	case p.State != store.ProposalUnrecovered && p.State != store.ProposalFailed:
		return ""
	case p.Written:
		t = i18n.T("Proposal #%d was applied and did not work. Its change is still in the compose file.", "La propuesta #%d se aplicó y no funcionó. Su cambio sigue en el compose.")
	default:
		t = i18n.T("Proposal #%d did not work.", "La propuesta #%d no funcionó.")
	}
	return fmt.Sprintf(t, p.ID)
}

// askBox es lo de "Pedir arreglo" de una página: el pedido, de qué trata y
// cómo va el ayudante.
type askBox struct {
	Text   string     `json:"text"` // vacío si no hay qué pedir
	Ref    string     `json:"ref"`  // lo que manda el botón a POST /ask
	Also   []string   `json:"also"` // otros servicios a mirar
	Helper helperView `json:"helper"`
}

func (s *server) askBoxFor(ctx context.Context, host, project, ref string, ids []string) askBox {
	b := askBox{Text: s.askFor(ctx, host, project, ids), Ref: ref, Also: []string{}}
	if s.helpers != nil && s.mcpToken != "" && host != "" && project != "" {
		b.Helper = s.helpers.view(host+"/"+project, s.latestProposal(ctx, host, project))
	}
	return b
}

// latestProposal es el id de la propuesta más nueva del stack; 0 si no hubo.
func (s *server) latestProposal(ctx context.Context, host, project string) int64 {
	ps, err := s.props.store.Proposals(ctx, host, project, 1)
	if err != nil {
		s.logger.Error("reading proposals", "err", err)
	}
	if len(ps) == 0 {
		return 0
	}
	return ps[0].ID
}
