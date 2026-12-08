package fachada

import (
	"context"
	"errors"
	"testing"

	"sd-balanceo/ms-cursos/dto"
	"sd-balanceo/ms-cursos/modelo"
)

// repoFalso es un repositorio en memoria para probar la fachada sin base de datos.
type repoFalso struct {
	cursos map[int64]modelo.Curso
	sigID  int64
}

func nuevoRepoFalso() *repoFalso {
	return &repoFalso{cursos: map[int64]modelo.Curso{}, sigID: 1}
}

func (r *repoFalso) Listar(context.Context) ([]modelo.Curso, error) {
	var l []modelo.Curso
	for i := int64(1); i < r.sigID; i++ {
		if c, ok := r.cursos[i]; ok {
			l = append(l, c)
		}
	}
	return l, nil
}

func (r *repoFalso) Obtener(_ context.Context, id int64) (modelo.Curso, error) {
	c, ok := r.cursos[id]
	if !ok {
		return modelo.Curso{}, modelo.ErrNoEncontrado
	}
	return c, nil
}

func (r *repoFalso) Crear(_ context.Context, c modelo.Curso) (modelo.Curso, error) {
	for _, e := range r.cursos {
		if e.Codigo == c.Codigo {
			return modelo.Curso{}, modelo.ErrCodigoDuplicado
		}
	}
	c.ID = r.sigID
	r.sigID++
	r.cursos[c.ID] = c
	return c, nil
}

func (r *repoFalso) ReservarCupo(ctx context.Context, id int64) (modelo.Curso, error) {
	c, err := r.Obtener(ctx, id)
	if err != nil {
		return modelo.Curso{}, err
	}
	if c.Inscritos >= c.Cupo {
		return modelo.Curso{}, modelo.ErrSinCupo
	}
	c.Inscritos++
	r.cursos[id] = c
	return c, nil
}

func (r *repoFalso) LiberarCupo(ctx context.Context, id int64) (modelo.Curso, error) {
	c, err := r.Obtener(ctx, id)
	if err != nil {
		return modelo.Curso{}, err
	}
	if c.Inscritos == 0 {
		return modelo.Curso{}, modelo.ErrSinInscritos
	}
	c.Inscritos--
	r.cursos[id] = c
	return c, nil
}

func TestCrearValida(t *testing.T) {
	f := Nueva(nuevoRepoFalso(), 1)
	casos := []dto.CrearCurso{
		{Codigo: "X", Nombre: "Curso", Creditos: 3, Cupo: 10},
		{Codigo: "SIS-999", Nombre: "", Creditos: 3, Cupo: 10},
		{Codigo: "SIS-999", Nombre: "Curso", Creditos: 0, Cupo: 10},
		{Codigo: "SIS-999", Nombre: "Curso", Creditos: 3, Cupo: 0},
	}
	for _, c := range casos {
		_, err := f.Crear(context.Background(), c)
		var val *modelo.ErrValidacion
		if !errors.As(err, &val) {
			t.Errorf("%+v: se esperaba error de validación, se obtuvo %v", c, err)
		}
	}
}

func TestCrearNormalizaCodigo(t *testing.T) {
	f := Nueva(nuevoRepoFalso(), 1)
	c, err := f.Crear(context.Background(), dto.CrearCurso{Codigo: "  sis-999 ", Nombre: "Curso", Creditos: 3, Cupo: 2})
	if err != nil {
		t.Fatal(err)
	}
	if c.Codigo != "SIS-999" || c.Disponibles != 2 {
		t.Fatalf("resultado inesperado: %+v", c)
	}
}

func TestReservarHastaAgotarCupo(t *testing.T) {
	f := Nueva(nuevoRepoFalso(), 1)
	c, _ := f.Crear(context.Background(), dto.CrearCurso{Codigo: "SIS-1", Nombre: "Curso", Creditos: 3, Cupo: 2})
	for i := 0; i < 2; i++ {
		if _, err := f.ReservarCupo(context.Background(), c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.ReservarCupo(context.Background(), c.ID); !errors.Is(err, modelo.ErrSinCupo) {
		t.Fatalf("se esperaba modelo.ErrSinCupo, se obtuvo %v", err)
	}
}

func TestReporte(t *testing.T) {
	repo := nuevoRepoFalso()
	f := Nueva(repo, 10)
	a, _ := f.Crear(context.Background(), dto.CrearCurso{Codigo: "A-1", Nombre: "Curso A", Creditos: 3, Cupo: 4})
	f.Crear(context.Background(), dto.CrearCurso{Codigo: "B-1", Nombre: "Curso B", Creditos: 3, Cupo: 4})
	f.ReservarCupo(context.Background(), a.ID)
	f.ReservarCupo(context.Background(), a.ID)

	rep, err := f.Reporte(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalCursos != 2 || rep.TotalInscritos != 2 || rep.CursoMasOcupado != "A-1" || rep.OcupacionPromedio != 25 {
		t.Fatalf("reporte inesperado: %+v", rep)
	}
}
