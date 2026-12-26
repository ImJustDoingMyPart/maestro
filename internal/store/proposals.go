package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
)

// ProposalState es el estado de una propuesta.
type ProposalState string

const (
	ProposalPending     ProposalState = "pending"     // espera a una persona
	ProposalApplying    ProposalState = "applying"    // escribiendo y corriendo el comando
	ProposalVerifying   ProposalState = "verifying"   // esperando a que el servicio esté sano
	ProposalReverting   ProposalState = "reverting"   // volviendo al archivo anterior
	ProposalResolved    ProposalState = "resolved"    // se aplicó y el servicio quedó bien
	ProposalUnrecovered ProposalState = "unrecovered" // se aplicó y el servicio no se recuperó
	ProposalReverted    ProposalState = "reverted"    // se volvió al archivo anterior
	ProposalRejected    ProposalState = "rejected"
	ProposalExpired     ProposalState = "expired" // pasó el plazo o el archivo cambió
	ProposalFailed      ProposalState = "failed"  // no se pudo escribir o el comando falló
)

// Open dice si todavía le falta algo: ocupa el lugar de su stack.
func (s ProposalState) Open() bool {
	switch s {
	case ProposalPending, ProposalApplying, ProposalVerifying, ProposalReverting:
		return true
	}
	return false
}

// Clases de propuesta. up y restart son también la acción que se corre;
// change escribe el compose y corre up.
const (
	ProposalChange  = "change"
	ProposalUp      = "up"
	ProposalRestart = "restart"
)

// Proposal es una propuesta de un agente. Ver la migración 017.
type Proposal struct {
	ID         int64
	Host       string
	Project    string
	Service    string
	Kind       string
	State      ProposalState
	Reason     string
	Evidence   string
	Unverified []string
	BaseHash   string
	EnvHash    string
	ResultHash string
	Ops        []proposal.Op
	Services   []string // los del compose que cambian; vacío si no cambia ninguno
	Diff       string
	Risks      []proposal.Risk
	Warnings   []string
	Created    time.Time
	Changed    time.Time
	Applied    time.Time // cero si no se llegó a correr el comando
	Watch      []string
	Written    bool
	Commit     string
	Detail     string
	Output     string
}

// ErrProposalOpen es que el stack ya tiene una propuesta abierta.
var ErrProposalOpen = errors.New("the stack already has an open proposal")

const proposalColumns = `id, host, project, service, kind, state, reason, evidence, unverified, base_hash, env_hash, result_hash,
	ops, services, diff, risks, warnings, created, changed, applied, watch, written, commit_hash, detail, output`

// AddProposal guarda una propuesta pendiente y devuelve su ID.
func (s *Store) AddProposal(ctx context.Context, p Proposal) (int64, error) {
	ops, err := json.Marshal(p.Ops)
	if err != nil {
		return 0, err
	}
	risks, err := json.Marshal(p.Risks)
	if err != nil {
		return 0, err
	}
	unverified, err := json.Marshal(p.Unverified)
	if err != nil {
		return 0, err
	}
	warnings, err := json.Marshal(p.Warnings)
	if err != nil {
		return 0, err
	}
	services, err := json.Marshal(p.Services)
	if err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO proposals (host, project, service, kind, state, reason, evidence, unverified, base_hash, env_hash, result_hash,
			ops, services, diff, risks, warnings, created, changed)
		VALUES (?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`,
		p.Host, p.Project, p.Service, p.Kind, p.Reason, p.Evidence, string(unverified), p.BaseHash, p.EnvHash, p.ResultHash,
		string(ops), string(services), p.Diff, string(risks), string(warnings), ms(p.Created), ms(p.Created))
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, ErrProposalOpen
	}
	return res.LastInsertId()
}

// MoveProposal pasa p a su State si en la base sigue en from, y guarda lo
// que cambia con el estado. false: ya no estaba en from (otra pestaña la
// aprobó, venció) o el stack tiene otra abierta. Es lo único que cambia el
// estado, así que dos pedidos a la vez no la aplican dos veces.
func (s *Store) MoveProposal(ctx context.Context, p Proposal, from ProposalState) (bool, error) {
	watch, err := json.Marshal(p.Watch)
	if err != nil {
		return false, err
	}
	var applied sql.NullInt64
	if !p.Applied.IsZero() {
		applied = sql.NullInt64{Int64: ms(p.Applied), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE OR IGNORE proposals
		SET state = ?, changed = ?, applied = ?, watch = ?, written = ?, commit_hash = ?, detail = ?, output = ?
		WHERE id = ? AND state = ?`,
		string(p.State), ms(p.Changed), applied, string(watch), p.Written, p.Commit, p.Detail, p.Output, p.ID, string(from))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Proposal busca una propuesta.
func (s *Store) Proposal(ctx context.Context, id int64) (Proposal, error) {
	ps, err := s.proposals(ctx, `WHERE id = ?`, id)
	if err != nil {
		return Proposal{}, err
	}
	if len(ps) == 0 {
		return Proposal{}, ErrNotFound
	}
	return ps[0], nil
}

// OpenProposals da las abiertas, de la más vieja a la más nueva.
func (s *Store) OpenProposals(ctx context.Context) ([]Proposal, error) {
	return s.proposals(ctx, `WHERE state IN ('pending', 'applying', 'verifying', 'reverting') ORDER BY id`)
}

// Proposals da las propuestas, de la más nueva a la más vieja, como mucho
// limit; con host y project, solo las de ese stack.
func (s *Store) Proposals(ctx context.Context, host, project string, limit int) ([]Proposal, error) {
	return s.proposals(ctx, `WHERE (? = '' OR (host = ? AND project = ?)) ORDER BY id DESC LIMIT ?`, project, host, project, limit)
}

// ClosedProposals da las que terminaron desde since, de la más nueva a la más
// vieja, como mucho limit.
func (s *Store) ClosedProposals(ctx context.Context, since time.Time, limit int) ([]Proposal, error) {
	return s.proposals(ctx, `WHERE changed >= ? AND state NOT IN ('pending', 'applying', 'verifying', 'reverting')
		ORDER BY changed DESC, id DESC LIMIT ?`, ms(since), limit)
}

// DeleteClosedProposals borra las que terminaron antes de before.
func (s *Store) DeleteClosedProposals(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM proposals
		WHERE changed < ? AND state NOT IN ('pending', 'applying', 'verifying', 'reverting')`, ms(before))
	return err
}

func (s *Store) proposals(ctx context.Context, where string, args ...any) ([]Proposal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+proposalColumns+` FROM proposals `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Proposal
	for rows.Next() {
		var (
			p                           Proposal
			state                       string
			ops, risks, warnings, watch string
			unverified, services        string
			created, changed            int64
			applied                     sql.NullInt64
		)
		if err := rows.Scan(&p.ID, &p.Host, &p.Project, &p.Service, &p.Kind, &state, &p.Reason, &p.Evidence, &unverified, &p.BaseHash, &p.EnvHash, &p.ResultHash,
			&ops, &services, &p.Diff, &risks, &warnings, &created, &changed, &applied, &watch, &p.Written, &p.Commit, &p.Detail, &p.Output); err != nil {
			return nil, err
		}
		for _, f := range []struct {
			src string
			dst any
		}{{ops, &p.Ops}, {services, &p.Services}, {unverified, &p.Unverified}, {risks, &p.Risks}, {warnings, &p.Warnings}, {watch, &p.Watch}} {
			if err := json.NewDecoder(strings.NewReader(f.src)).Decode(f.dst); err != nil {
				return nil, err
			}
		}
		p.State, p.Created, p.Changed = ProposalState(state), fromMS(created), fromMS(changed)
		if applied.Valid {
			p.Applied = fromMS(applied.Int64)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
