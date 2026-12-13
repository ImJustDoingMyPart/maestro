// Package i18n elige el idioma de los textos que ve una persona: la
// interfaz, los avisos, el informe para IA y los errores que llegan a la
// pantalla. Cada texto se escribe en los dos idiomas en el mismo lugar
// (T("Services", "Servicios")), así ninguno puede quedar sin traducir ni
// desfasarse de un catálogo aparte. Los logs y la ayuda de la línea de
// comandos van solo en inglés.
//
// El idioma es uno por proceso: el hub lo toma de maestro.yaml o de la
// interfaz, y cada agent, del hub que le pide (Accept-Language).
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Lang es un idioma soportado.
type Lang string

const (
	EN Lang = "en"
	ES Lang = "es"

	// Default es el idioma cuando nadie eligió otro.
	Default = EN
)

// spanish en vez de un Lang: el valor cero es el idioma por defecto.
var spanish atomic.Bool

// Valid dice si s es el código de un idioma soportado.
func Valid(s string) bool { return s == string(EN) || s == string(ES) }

// Set cambia el idioma del proceso. Un código que no es un idioma soportado
// no cambia nada.
func Set(l Lang) {
	if Valid(string(l)) {
		spanish.Store(l == ES)
	}
}

// Get da el idioma del proceso.
func Get() Lang {
	if spanish.Load() {
		return ES
	}
	return EN
}

// T elige entre el texto en inglés y el texto en castellano.
func T(en, es string) string {
	if spanish.Load() {
		return es
	}
	return en
}

// Plural da "1 service" o "3 services" en el idioma elegido.
func Plural(n int, one, many, uno, muchos string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, T(one, uno))
	}
	return fmt.Sprintf("%d %s", n, T(many, muchos))
}

// Decimal pone la coma decimal del castellano en un número ya formateado.
func Decimal(s string) string {
	if spanish.Load() {
		return strings.Replace(s, ".", ",", 1)
	}
	return s
}

// Error es un error con texto en los dos idiomas, para los errores que se
// declaran como variables: el idioma se elige al leerlo, no al crearlo.
// errors.Is los compara por identidad, como a los de errors.New.
type Error struct{ EN, ES string }

// NewError crea un Error.
func NewError(en, es string) *Error { return &Error{en, es} }

func (e *Error) Error() string { return T(e.EN, e.ES) }
