package agent

import (
	"encoding/json"
	"testing"
)

// Un agent de antes no manda limit, y uno nuevo lo omite si el sensor no lo
// publica.
func TestTempSinLimite(t *testing.T) {
	var v TempValue
	if err := json.Unmarshal([]byte(`{"chip":"k10temp","label":"Tctl","celsius":50}`), &v); err != nil || v.Limit != 0 || v.Celsius != 50 {
		t.Errorf("%+v, %v", v, err)
	}
	if b, _ := json.Marshal(v); string(b) != `{"chip":"k10temp","label":"Tctl","celsius":50}` {
		t.Errorf("%s", b)
	}
}
