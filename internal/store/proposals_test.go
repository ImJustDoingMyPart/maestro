package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
)

func TestPropuestas(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p := Proposal{
		Host: "vm", Project: "media", Service: "media/jellyfin", Kind: ProposalChange,
		Reason: "motivo", Evidence: "evidencia", BaseHash: "a", ResultHash: "b",
		Ops: []proposal.Op{{Line: 2, Old: []string{"x"}, New: []string{"y", "z"}}}, Diff: "-x\n+y",
		Risks: []proposal.Risk{{Kind: proposal.RiskImage, Service: "jellyfin", Value: "x:2"}}, Warnings: []string{"aviso"}, Services: []string{"jellyfin"},
		Created: t0,
	}
	id, err := s.AddProposal(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID, p.State, p.Changed = id, ProposalPending, t0
	got, err := s.Proposal(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Watch = []string{}
	got.Created, got.Changed, p.Created, p.Changed = got.Created.UTC(), got.Changed.UTC(), t0, t0
	if !reflect.DeepEqual(got, p) {
		t.Errorf("vuelve distinta:\n%+v\n%+v", got, p)
	}

	// Una abierta por stack; otro stack sí puede.
	if _, err := s.AddProposal(ctx, p); !errors.Is(err, ErrProposalOpen) {
		t.Errorf("segunda en el mismo stack: %v", err)
	}
	other := p
	other.Project = "fotos"
	otherID, err := s.AddProposal(ctx, other)
	if err != nil {
		t.Fatal(err)
	}

	// El que llega segundo no la mueve.
	next := got
	next.State, next.Changed, next.Watch = ProposalApplying, t0.Add(time.Minute), []string{"media/jellyfin"}
	for i, want := range []bool{true, false} {
		if ok, err := s.MoveProposal(ctx, next, ProposalPending); err != nil || ok != want {
			t.Errorf("mover, vez %d: %v %v", i+1, ok, err)
		}
	}

	// Terminada, deja lugar; volver a abrirla con otra abierta no se puede.
	next.State, next.Written, next.Applied = ProposalUnrecovered, true, t0.Add(2*time.Minute)
	if ok, err := s.MoveProposal(ctx, next, ProposalApplying); err != nil || !ok {
		t.Fatalf("terminar: %v %v", ok, err)
	}
	if _, err := s.AddProposal(ctx, p); err != nil {
		t.Errorf("con la anterior terminada: %v", err)
	}
	next.State = ProposalReverting
	if ok, err := s.MoveProposal(ctx, next, ProposalUnrecovered); err != nil || ok {
		t.Errorf("reabrir con otra abierta: %v %v", ok, err)
	}

	open, err := s.OpenProposals(ctx)
	if err != nil || len(open) != 2 || open[0].ID != otherID {
		t.Errorf("abiertas: %+v %v", open, err)
	}
	if ps, err := s.Proposals(ctx, "vm", "media", 10); err != nil || len(ps) != 2 || ps[0].ID < ps[1].ID || !ps[1].Written || ps[1].Applied.IsZero() {
		t.Errorf("del stack: %+v %v", ps, err)
	}
	if ps, err := s.Proposals(ctx, "", "", 10); err != nil || len(ps) != 3 {
		t.Errorf("todas: %d %v", len(ps), err)
	}
	if ps, err := s.ClosedProposals(ctx, t0, 10); err != nil || len(ps) != 1 || ps[0].ID != id {
		t.Errorf("terminadas: %+v %v", ps, err)
	}
	if err := s.DeleteClosedProposals(ctx, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ps, _ := s.Proposals(ctx, "", "", 10); len(ps) != 2 {
		t.Errorf("borrar solo borra las terminadas: quedan %d", len(ps))
	}
	if _, err := s.Proposal(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("la borrada: %v", err)
	}
}
