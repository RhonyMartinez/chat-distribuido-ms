// Package modelo define la entidad Matricula y los errores de dominio de ms-matriculas.
package modelo

import (
	"errors"
	"fmt"
	"time"
)

// Matricula es la entidad persistida.
type Matricula struct {
	ID               int64
	CodigoEstudiante string
	CursoID          int64
	Periodo          string
	CreadaEn         time.Time
}

// Errores de dominio.
var (
	ErrDuplicada          = errors.New("el estudiante ya está matriculado en ese curso y periodo")
	ErrCursoNoExiste      = errors.New("el curso no existe")
	ErrSinCupo            = errors.New("el curso no tiene cupos disponibles")
	ErrCursosNoDisponible = errors.New("ms-cursos no está disponible")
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
