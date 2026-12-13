package collect

import (
	"os"
	"testing"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

// Los tests comprueban los textos en castellano; el inglés, que es el
// idioma por defecto, lo cubre internal/i18n y lo que cada uno fije.
func TestMain(m *testing.M) {
	i18n.Set(i18n.ES)
	os.Exit(m.Run())
}
