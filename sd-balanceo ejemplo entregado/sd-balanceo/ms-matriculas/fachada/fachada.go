// Package fachada es la capa de negocio de ms-matriculas: valida y orquesta
// la matrícula entre su repositorio y ms-cursos.
package fachada

import (
	"context"
	"log"
	"regexp"
	"strings"

	"sd-balanceo/ms-matriculas/cliente"
	"sd-balanceo/ms-matriculas/dto"
	"sd-balanceo/ms-matriculas/modelo"
	"sd-balanceo/ms-matriculas/repositorio"
)

var (
	reCodigoEstudiante = regexp.MustCompile(`^[0-9]{6,12}$`)
	rePeriodo          = regexp.MustCompile(`^[0-9]{4}-[12]$`)
)

// Fachada orquesta la matrícula: valida, consulta a ms-cursos, reserva el
// cupo y guarda la matrícula. Si el guardado falla, compensa liberando el
// cupo (un mini-patrón Saga).
type Fachada struct {
	repo   repositorio.Repositorio
	cursos cliente.Cursos
}

// Nueva crea la fachada.
func Nueva(repo repositorio.Repositorio, cursos cliente.Cursos) *Fachada {
	return &Fachada{repo: repo, cursos: cursos}
}

// Matricular devuelve la matrícula creada y la instancia de ms-cursos que
// reservó el cupo.
func (f *Fachada) Matricular(ctx context.Context, req dto.Matricular) (dto.Matricula, string, error) {
	codigo := strings.TrimSpace(req.CodigoEstudiante)
	periodo := strings.TrimSpace(req.Periodo)

	switch {
	case !reCodigoEstudiante.MatchString(codigo):
		return dto.Matricula{}, "", modelo.Validacion("codigo_estudiante", "debe tener entre 6 y 12 dígitos")
	case req.CursoID <= 0:
		return dto.Matricula{}, "", modelo.Validacion("curso_id", "debe ser positivo")
	case !rePeriodo.MatchString(periodo):
		return dto.Matricula{}, "", modelo.Validacion("periodo", "formato AAAA-1 o AAAA-2")
	}

	existe, err := f.repo.Existe(ctx, codigo, req.CursoID, periodo)
	if err != nil {
		return dto.Matricula{}, "", err
	}
	if existe {
		return dto.Matricula{}, "", modelo.ErrDuplicada
	}

	// 1) Reservar cupo en ms-cursos (llamada entre servicios, balanceada).
	instCursos, err := f.cursos.Reservar(ctx, req.CursoID)
	if err != nil {
		return dto.Matricula{}, instCursos, err
	}

	// 2) Guardar la matrícula. Si falla, compensar.
	m, err := f.repo.Crear(ctx, modelo.Matricula{CodigoEstudiante: codigo, CursoID: req.CursoID, Periodo: periodo})
	if err != nil {
		if _, errLib := f.cursos.Liberar(context.WithoutCancel(ctx), req.CursoID); errLib != nil {
			// Sin reintentos ni cola: el cupo queda reservado de más.
			// Buen punto de discusión: ¿cómo lo resolvería una Saga real?
			log.Printf("compensación fallida para curso %d: %v", req.CursoID, errLib)
		}
		return dto.Matricula{}, instCursos, err
	}
	return aDTO(m), instCursos, nil
}

func (f *Fachada) ListarPorEstudiante(ctx context.Context, codigo string) ([]dto.Matricula, error) {
	codigo = strings.TrimSpace(codigo)
	if !reCodigoEstudiante.MatchString(codigo) {
		return nil, modelo.Validacion("codigo_estudiante", "debe tener entre 6 y 12 dígitos")
	}
	lista, err := f.repo.ListarPorEstudiante(ctx, codigo)
	if err != nil {
		return nil, err
	}
	resultado := make([]dto.Matricula, len(lista))
	for i, m := range lista {
		resultado[i] = aDTO(m)
	}
	return resultado, nil
}

// Disponibilidad consulta un curso en ms-cursos (lectura entre servicios).
func (f *Fachada) Disponibilidad(ctx context.Context, cursoID int64) (dto.Disponibilidad, string, error) {
	if cursoID <= 0 {
		return dto.Disponibilidad{}, "", modelo.Validacion("curso_id", "debe ser positivo")
	}
	c, inst, err := f.cursos.Obtener(ctx, cursoID)
	if err != nil {
		return dto.Disponibilidad{}, inst, err
	}
	return dto.Disponibilidad{
		CursoID: c.ID, Codigo: c.Codigo, Nombre: c.Nombre,
		Cupo: c.Cupo, Inscritos: c.Inscritos, Disponibles: c.Disponibles,
		HayCupo: c.Disponibles > 0,
	}, inst, nil
}

// aDTO convierte la entidad en el objeto que se expone por la API.
func aDTO(m modelo.Matricula) dto.Matricula {
	return dto.Matricula{
		ID: m.ID, CodigoEstudiante: m.CodigoEstudiante, CursoID: m.CursoID,
		Periodo: m.Periodo, CreadaEn: m.CreadaEn,
	}
}
