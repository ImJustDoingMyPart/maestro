package hub

import (
	"context"
	"testing"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

type fakeLangs string

func (f fakeLangs) Language(context.Context) (string, error)  { return string(f), nil }
func (f fakeLangs) SetLanguage(context.Context, string) error { return nil }

// maestro.yaml gana a lo elegido en la interfaz, y sin nada es inglés.
func TestStartLanguage(t *testing.T) {
	defer i18n.Set(i18n.ES) // el de los demás tests
	for _, tt := range []struct {
		file, db string
		want     i18n.Lang
	}{
		{"", "", i18n.EN},
		{"", "es", i18n.ES},
		{"en", "es", i18n.EN},
		{"es", "", i18n.ES},
	} {
		i18n.Set(i18n.ES)
		if err := startLanguage(context.Background(), tt.file, fakeLangs(tt.db)); err != nil {
			t.Fatal(err)
		}
		if i18n.Get() != tt.want {
			t.Errorf("archivo %q, base %q: idioma %s, quería %s", tt.file, tt.db, i18n.Get(), tt.want)
		}
	}
}
