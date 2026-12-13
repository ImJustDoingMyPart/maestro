package i18n

import (
	"errors"
	"testing"
)

func TestIdioma(t *testing.T) {
	defer Set(Default)
	err := NewError("not found", "no encontrado")
	if Get() != EN || T("a", "b") != "a" {
		t.Fatalf("el idioma por defecto es inglés, Get() = %s", Get())
	}
	Set(ES)
	if Get() != ES || T("a", "b") != "b" || err.Error() != "no encontrado" {
		t.Errorf("en castellano: Get() = %s, error = %q", Get(), err)
	}
	Set("fr") // no soportado: no cambia nada
	if Get() != ES {
		t.Errorf("un idioma desconocido cambió a %s", Get())
	}
	if got := Plural(2, "day", "days", "día", "días") + " · " + Decimal("1.5"); got != "2 días · 1,5" {
		t.Errorf("= %q", got)
	}
	Set(EN)
	if got := Plural(1, "day", "days", "día", "días") + " · " + Decimal("1.5"); got != "1 day · 1.5" {
		t.Errorf("= %q", got)
	}
	if !errors.Is(err, err) || err.Error() != "not found" {
		t.Errorf("error = %q", err)
	}
}
