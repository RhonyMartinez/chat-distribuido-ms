// Package controlador es la capa de presentación de ms-matriculas.
package controlador

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"sd-balanceo/ms-matriculas/dto"
	"sd-balanceo/ms-matriculas/fachada"
	"sd-balanceo/ms-matriculas/modelo"
	"sd-balanceo/ms-matriculas/web"
)

// Controlador atiende las rutas /matriculas.
type Controlador struct {
	fachada *fachada.Fachada
}

// Nuevo crea el controlador.
func Nuevo(f *fachada.Fachada) *Controlador {
	return &Controlador{fachada: f}
}

// Registrar asocia las rutas al mux.
func (c *Controlador) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("POST /matriculas", c.matricular)
	mux.HandleFunc("GET /matriculas/estudiante/{codigo}", c.listarPorEstudiante)
	mux.HandleFunc("GET /matriculas/disponibilidad/{cursoId}", c.disponibilidad)
}

func (c *Controlador) matricular(w http.ResponseWriter, r *http.Request) {
	var req dto.Matricular
	if err := web.LeerJSON(r, &req); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	m, inst, err := c.fachada.Matricular(r.Context(), req)
	marcarInstanciaCursos(w, inst)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusCreated, m)
}

func (c *Controlador) listarPorEstudiante(w http.ResponseWriter, r *http.Request) {
	lista, err := c.fachada.ListarPorEstudiante(r.Context(), r.PathValue("codigo"))
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, lista)
}

func (c *Controlador) disponibilidad(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("cursoId"), 10, 64)
	if err != nil {
		web.Error(w, http.StatusBadRequest, "cursoId: debe ser numérico")
		return
	}
	d, inst, err := c.fachada.Disponibilidad(r.Context(), id)
	marcarInstanciaCursos(w, inst)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, d)
}

// marcarInstanciaCursos expone qué instancia de ms-cursos se usó, para que
// k6 pueda medir el balanceo de las llamadas entre servicios.
func marcarInstanciaCursos(w http.ResponseWriter, inst string) {
	if inst != "" {
		w.Header().Set(web.HeaderCursosInstancia, inst)
	}
}

func responderError(w http.ResponseWriter, err error) {
	var val *modelo.ErrValidacion
	switch {
	case errors.As(err, &val):
		web.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, modelo.ErrCursoNoExiste):
		web.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, modelo.ErrDuplicada), errors.Is(err, modelo.ErrSinCupo):
		web.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, modelo.ErrCursosNoDisponible):
		log.Printf("dependencia caída: %v", err)
		web.Error(w, http.StatusServiceUnavailable, modelo.ErrCursosNoDisponible.Error())
	default:
		log.Printf("error interno: %v", err)
		web.Error(w, http.StatusInternalServerError, "error interno")
	}
}
