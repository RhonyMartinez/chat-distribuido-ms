// Package fachada es la capa de negocio de ms-cursos: validaciones, reglas
// y conversión entre entidades (modelo) y objetos de la API (dto).
// El controlador solo habla con la fachada; la fachada solo habla con el
// repositorio, a través de su interfaz.
package fachada

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"time"

	"sd-balanceo/ms-cursos/dto"
	"sd-balanceo/ms-cursos/modelo"
	"sd-balanceo/ms-cursos/repositorio"
)

// Fachada concentra la lógica de negocio de ms-cursos.
type Fachada struct {
	repo         repositorio.Repositorio
	costoReporte int
}

// Nueva crea la fachada. costoReporte es el número de iteraciones de
// SHA-256 por curso que hace el reporte (simula un cálculo pesado).
func Nueva(repo repositorio.Repositorio, costoReporte int) *Fachada {
	return &Fachada{repo: repo, costoReporte: costoReporte}
}

func (f *Fachada) Listar(ctx context.Context) ([]dto.Curso, error) {
	lista, err := f.repo.Listar(ctx)
	if err != nil {
		return nil, err
	}
	resultado := make([]dto.Curso, len(lista))
	for i, c := range lista {
		resultado[i] = aDTO(c)
	}
	return resultado, nil
}

func (f *Fachada) Obtener(ctx context.Context, id int64) (dto.Curso, error) {
	if id <= 0 {
		return dto.Curso{}, modelo.Validacion("id", "debe ser positivo")
	}
	c, err := f.repo.Obtener(ctx, id)
	if err != nil {
		return dto.Curso{}, err
	}
	return aDTO(c), nil
}

func (f *Fachada) Crear(ctx context.Context, req dto.CrearCurso) (dto.Curso, error) {
	codigo := strings.ToUpper(strings.TrimSpace(req.Codigo))
	nombre := strings.TrimSpace(req.Nombre)

	switch {
	case len(codigo) < 3 || len(codigo) > 20:
		return dto.Curso{}, modelo.Validacion("codigo", "debe tener entre 3 y 20 caracteres")
	case len(nombre) < 3 || len(nombre) > 120:
		return dto.Curso{}, modelo.Validacion("nombre", "debe tener entre 3 y 120 caracteres")
	case req.Creditos < 1 || req.Creditos > 10:
		return dto.Curso{}, modelo.Validacion("creditos", "debe estar entre 1 y 10")
	case req.Cupo < 1 || req.Cupo > 1000000:
		return dto.Curso{}, modelo.Validacion("cupo", "debe estar entre 1 y 1000000")
	}

	c, err := f.repo.Crear(ctx, modelo.Curso{Codigo: codigo, Nombre: nombre, Creditos: req.Creditos, Cupo: req.Cupo})
	if err != nil {
		return dto.Curso{}, err
	}
	return aDTO(c), nil
}

func (f *Fachada) ReservarCupo(ctx context.Context, id int64) (dto.Curso, error) {
	if id <= 0 {
		return dto.Curso{}, modelo.Validacion("id", "debe ser positivo")
	}
	c, err := f.repo.ReservarCupo(ctx, id)
	if err != nil {
		return dto.Curso{}, err
	}
	return aDTO(c), nil
}

func (f *Fachada) LiberarCupo(ctx context.Context, id int64) (dto.Curso, error) {
	if id <= 0 {
		return dto.Curso{}, modelo.Validacion("id", "debe ser positivo")
	}
	c, err := f.repo.LiberarCupo(ctx, id)
	if err != nil {
		return dto.Curso{}, err
	}
	return aDTO(c), nil
}

// Reporte calcula estadísticas de ocupación y, a propósito, consume CPU
// (iteraciones de SHA-256). Es el endpoint para pruebas de estrés y de
// escalado: con una sola instancia se satura rápido y al agregar
// instancias se nota la mejora.
func (f *Fachada) Reporte(ctx context.Context) (dto.Reporte, error) {
	inicio := time.Now()
	lista, err := f.repo.Listar(ctx)
	if err != nil {
		return dto.Reporte{}, err
	}

	rep := dto.Reporte{TotalCursos: len(lista), CostoIteraciones: f.costoReporte}
	mayor := -1.0
	suma := 0.0
	huella := sha256.Sum256([]byte("reporte"))

	for _, c := range lista {
		rep.TotalCupos += c.Cupo
		rep.TotalInscritos += c.Inscritos
		ocup := float64(c.Inscritos) / float64(c.Cupo)
		suma += ocup
		if ocup > mayor {
			mayor = ocup
			rep.CursoMasOcupado = c.Codigo
		}
		// Trabajo de CPU simulado.
		h := sha256.Sum256([]byte(c.Codigo))
		for i := 0; i < f.costoReporte; i++ {
			h = sha256.Sum256(h[:])
		}
		for i := range huella {
			huella[i] ^= h[i]
		}
		if ctx.Err() != nil { // el cliente se fue: no seguir gastando CPU
			return dto.Reporte{}, ctx.Err()
		}
	}
	if len(lista) > 0 {
		rep.OcupacionPromedio = math.Round(suma/float64(len(lista))*10000) / 100
	}
	rep.Huella = hex.EncodeToString(huella[:8])
	rep.DuracionMs = time.Since(inicio).Milliseconds()
	return rep, nil
}

// aDTO convierte la entidad en el objeto que se expone por la API.
func aDTO(c modelo.Curso) dto.Curso {
	return dto.Curso{
		ID:          c.ID,
		Codigo:      c.Codigo,
		Nombre:      c.Nombre,
		Creditos:    c.Creditos,
		Cupo:        c.Cupo,
		Inscritos:   c.Inscritos,
		Disponibles: c.Cupo - c.Inscritos,
	}
}
