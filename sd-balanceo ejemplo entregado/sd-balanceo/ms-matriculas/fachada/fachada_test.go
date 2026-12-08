package fachada

import (
	"context"
	"errors"
	"testing"

	"sd-balanceo/ms-matriculas/cliente"
	"sd-balanceo/ms-matriculas/dto"
	"sd-balanceo/ms-matriculas/modelo"
)

type repoFalso struct {
	datos    []modelo.Matricula
	fallarAl bool // simula fallo al guardar
}

func (r *repoFalso) Crear(_ context.Context, m modelo.Matricula) (modelo.Matricula, error) {
	if r.fallarAl {
		return modelo.Matricula{}, errors.New("base de datos caída")
	}
	m.ID = int64(len(r.datos) + 1)
	r.datos = append(r.datos, m)
	return m, nil
}

func (r *repoFalso) Existe(_ context.Context, c string, id int64, p string) (bool, error) {
	for _, m := range r.datos {
		if m.CodigoEstudiante == c && m.CursoID == id && m.Periodo == p {
			return true, nil
		}
	}
	return false, nil
}

func (r *repoFalso) ListarPorEstudiante(_ context.Context, c string) ([]modelo.Matricula, error) {
	var l []modelo.Matricula
	for _, m := range r.datos {
		if m.CodigoEstudiante == c {
			l = append(l, m)
		}
	}
	return l, nil
}

type cursosFalso struct {
	cupo      int
	reservas  int
	liberadas int
	caido     bool
}

func (c *cursosFalso) Obtener(_ context.Context, id int64) (cliente.CursoRemoto, string, error) {
	if c.caido {
		return cliente.CursoRemoto{}, "cursos-1", modelo.ErrCursosNoDisponible
	}
	return cliente.CursoRemoto{ID: id, Codigo: "SIS-501", Cupo: c.cupo, Inscritos: c.reservas, Disponibles: c.cupo - c.reservas}, "cursos-1", nil
}

func (c *cursosFalso) Reservar(context.Context, int64) (string, error) {
	if c.caido {
		return "cursos-1", modelo.ErrCursosNoDisponible
	}
	if c.reservas >= c.cupo {
		return "cursos-1", modelo.ErrSinCupo
	}
	c.reservas++
	return "cursos-2", nil
}

func (c *cursosFalso) Liberar(context.Context, int64) (string, error) {
	c.reservas--
	c.liberadas++
	return "cursos-1", nil
}

func req() dto.Matricular {
	return dto.Matricular{CodigoEstudiante: "104620011", CursoID: 8, Periodo: "2026-2"}
}

func TestMatricularExitosa(t *testing.T) {
	f := Nueva(&repoFalso{}, &cursosFalso{cupo: 5})
	m, inst, err := f.Matricular(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != 1 || inst != "cursos-2" {
		t.Fatalf("resultado inesperado: %+v, %s", m, inst)
	}
}

func TestMatriculaDuplicada(t *testing.T) {
	f := Nueva(&repoFalso{}, &cursosFalso{cupo: 5})
	f.Matricular(context.Background(), req())
	if _, _, err := f.Matricular(context.Background(), req()); !errors.Is(err, modelo.ErrDuplicada) {
		t.Fatalf("se esperaba modelo.ErrDuplicada, se obtuvo %v", err)
	}
}

func TestValidaciones(t *testing.T) {
	f := Nueva(&repoFalso{}, &cursosFalso{cupo: 5})
	malas := []dto.Matricular{
		{CodigoEstudiante: "12", CursoID: 1, Periodo: "2026-1"},
		{CodigoEstudiante: "104620011", CursoID: 0, Periodo: "2026-1"},
		{CodigoEstudiante: "104620011", CursoID: 1, Periodo: "2026-3"},
	}
	for _, r := range malas {
		var val *modelo.ErrValidacion
		if _, _, err := f.Matricular(context.Background(), r); !errors.As(err, &val) {
			t.Errorf("%+v: se esperaba error de validación, se obtuvo %v", r, err)
		}
	}
}

func TestCompensacionAlFallarGuardado(t *testing.T) {
	cursos := &cursosFalso{cupo: 5}
	f := Nueva(&repoFalso{fallarAl: true}, cursos)
	if _, _, err := f.Matricular(context.Background(), req()); err == nil {
		t.Fatal("se esperaba error")
	}
	if cursos.liberadas != 1 || cursos.reservas != 0 {
		t.Fatalf("no se compensó la reserva: %+v", cursos)
	}
}

func TestCursosCaido(t *testing.T) {
	f := Nueva(&repoFalso{}, &cursosFalso{cupo: 5, caido: true})
	if _, _, err := f.Matricular(context.Background(), req()); !errors.Is(err, modelo.ErrCursosNoDisponible) {
		t.Fatalf("se esperaba modelo.ErrCursosNoDisponible, se obtuvo %v", err)
	}
}
