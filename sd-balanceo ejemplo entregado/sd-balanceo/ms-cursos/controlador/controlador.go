// Package controlador es la capa de presentación de ms-cursos: solo traduce
// HTTP ⇄ fachada. No contiene reglas de negocio.
package controlador

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"sd-balanceo/ms-cursos/dto"
	"sd-balanceo/ms-cursos/fachada"
	"sd-balanceo/ms-cursos/modelo"
	"sd-balanceo/ms-cursos/web"
)

// Controlador atiende las rutas /cursos.
type Controlador struct {
	fachada *fachada.Fachada
}

// Nuevo crea el controlador.
func Nuevo(f *fachada.Fachada) *Controlador {
	return &Controlador{fachada: f}
}

// Registrar asocia las rutas al mux (patrones de Go 1.22+).
func (c *Controlador) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /cursos", c.listar)
	mux.HandleFunc("POST /cursos", c.crear)
	mux.HandleFunc("GET /cursos/reporte", c.reporte) // más específico que /cursos/{id}
	mux.HandleFunc("GET /cursos/{id}", c.obtener)
	mux.HandleFunc("POST /cursos/{id}/reservas", c.reservar)
	mux.HandleFunc("DELETE /cursos/{id}/reservas", c.liberar)
}

func (c *Controlador) listar(w http.ResponseWriter, r *http.Request) {
	lista, err := c.fachada.Listar(r.Context())
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, lista)
}

func (c *Controlador) obtener(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	curso, err := c.fachada.Obtener(r.Context(), id)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, curso)
}

func (c *Controlador) crear(w http.ResponseWriter, r *http.Request) {
	var req dto.CrearCurso
	if err := web.LeerJSON(r, &req); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	curso, err := c.fachada.Crear(r.Context(), req)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusCreated, curso)
}

func (c *Controlador) reservar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	curso, err := c.fachada.ReservarCupo(r.Context(), id)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, curso)
}

func (c *Controlador) liberar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	curso, err := c.fachada.LiberarCupo(r.Context(), id)
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, curso)
}

func (c *Controlador) reporte(w http.ResponseWriter, r *http.Request) {
	rep, err := c.fachada.Reporte(r.Context())
	if err != nil {
		responderError(w, err)
		return
	}
	web.JSON(w, http.StatusOK, rep)
}

func idDeRuta(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		web.Error(w, http.StatusBadRequest, "id: debe ser numérico")
		return 0, false
	}
	return id, true
}

// responderError traduce errores de dominio a códigos HTTP.
func responderError(w http.ResponseWriter, err error) {
	var val *modelo.ErrValidacion
	switch {
	case errors.As(err, &val):
		web.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, modelo.ErrNoEncontrado):
		web.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, modelo.ErrSinCupo), errors.Is(err, modelo.ErrSinInscritos), errors.Is(err, modelo.ErrCodigoDuplicado):
		web.Error(w, http.StatusConflict, err.Error())
	default:
		log.Printf("error interno: %v", err)
		web.Error(w, http.StatusInternalServerError, "error interno")
	}
}
