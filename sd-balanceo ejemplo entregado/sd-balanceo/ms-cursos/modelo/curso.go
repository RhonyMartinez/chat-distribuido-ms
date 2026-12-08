// Package modelo define la entidad Curso y los errores de dominio de ms-cursos.
package modelo

import (
	"errors"
	"fmt"
)

// Curso es la entidad que se guarda en la base de datos.
type Curso struct {
	ID        int64
	Codigo    string
	Nombre    string
	Creditos  int
	Cupo      int
	Inscritos int
}

// Errores de dominio. El controlador los traduce a códigos HTTP.
var (
	ErrNoEncontrado    = errors.New("curso no encontrado")
	ErrSinCupo         = errors.New("el curso no tiene cupos disponibles")
	ErrSinInscritos    = errors.New("el curso no tiene inscritos para liberar")
	ErrCodigoDuplicado = errors.New("ya existe un curso con ese código")
)

// ErrValidacion indica un dato de entrada inválido (→ HTTP 400).
type ErrValidacion struct {
	Campo   string
	Mensaje string
}

func (e *ErrValidacion) Error() string { return fmt.Sprintf("%s: %s", e.Campo, e.Mensaje) }

// Validacion crea un error de validación.
func Validacion(campo, mensaje string) error {
	return &ErrValidacion{Campo: campo, Mensaje: mensaje}
}
