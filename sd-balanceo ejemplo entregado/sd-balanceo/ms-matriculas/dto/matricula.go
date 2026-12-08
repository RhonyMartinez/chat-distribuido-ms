// Package dto define los objetos que entran y salen por la API de ms-matriculas.
package dto

import "time"

// Matricular es el cuerpo de POST /matriculas.
type Matricular struct {
	CodigoEstudiante string `json:"codigo_estudiante"`
	CursoID          int64  `json:"curso_id"`
	Periodo          string `json:"periodo"`
}

// Matricula es la representación pública de una matrícula.
type Matricula struct {
	ID               int64     `json:"id"`
	CodigoEstudiante string    `json:"codigo_estudiante"`
	CursoID          int64     `json:"curso_id"`
	Periodo          string    `json:"periodo"`
	CreadaEn         time.Time `json:"creada_en"`
}

// Disponibilidad resume los cupos de un curso consultado en ms-cursos.
type Disponibilidad struct {
	CursoID     int64  `json:"curso_id"`
	Codigo      string `json:"codigo"`
	Nombre      string `json:"nombre"`
	Cupo        int    `json:"cupo"`
	Inscritos   int    `json:"inscritos"`
	Disponibles int    `json:"disponibles"`
	HayCupo     bool   `json:"hay_cupo"`
}
