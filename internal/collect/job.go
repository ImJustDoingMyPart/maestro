package collect

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

// errLate es una fuente que no contestó a tiempo para esta muestra.
var errLate = i18n.NewError("no answer yet", "todavía no contestó")

// job corre una lectura lenta (Docker, smartctl, un statfs) en su propia
// goroutine, de a una por vez. Cancelar el contexto no alcanza para todas:
// un proceso trabado en el kernel esperando a un disco no muere ni con
// SIGKILL. Si una lectura no vuelve, queda esa goroutine esperando y las
// muestras siguen sin ella.
//
// El resultado vuelve solo por el canal: una lectura que termina tarde no
// toca nada del colector. Los métodos los llama solo la goroutine de Run.
type job[T any] struct {
	ch chan jobResult[T] // nil: no hay ninguna en curso
}

type jobResult[T any] struct {
	v   T
	err error
}

// start corre f con ese plazo, si no hay otra en curso. Dice si arrancó.
func (j *job[T]) start(ctx context.Context, timeout time.Duration, f func(context.Context) (T, error)) bool {
	if j.ch != nil {
		return false
	}
	ch := make(chan jobResult[T], 1) // con lugar: si nadie espera, no queda bloqueada
	j.ch = ch
	go func() {
		var r jobResult[T]
		defer func() {
			if p := recover(); p != nil {
				r.err = fmt.Errorf("panic: %v", p)
			}
			ch <- r
		}()
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		r.v, r.err = f(ctx)
	}()
	return true
}

// wait espera el resultado hasta que se cierre done; si no llegó, errLate, y
// la lectura sigue en curso. Sin ninguna en curso, también errLate.
func (j *job[T]) wait(done <-chan struct{}) (T, error) {
	var zero T
	if j.ch == nil {
		return zero, errLate
	}
	select { // si están las dos cosas, gana el resultado
	case r := <-j.ch:
		j.ch = nil
		return r.v, r.err
	default:
	}
	select {
	case r := <-j.ch:
		j.ch = nil
		return r.v, r.err
	case <-done:
		return zero, errLate
	}
}

// closed es un canal ya cerrado: wait(closed) mira sin esperar.
var closed = func() chan struct{} { c := make(chan struct{}); close(c); return c }()

// ready da el resultado de una lectura que ya terminó.
func (j *job[T]) ready() (v T, err error, ok bool) {
	v, err = j.wait(closed)
	return v, err, !errors.Is(err, errLate)
}
