// Package dto define los objetos que entran y salen por la API de ms-cursos.
// Separarlos de la entidad permite cambiar la base de datos sin cambiar la API.
package dto

// Curso es la representación pública de un curso.
type Curso struct {
	ID          int64  `json:"id"`
	Codigo      string `json:"codigo"`
	Nombre      string `json:"nombre"`
	Creditos    int    `json:"creditos"`
	Cupo        int    `json:"cupo"`
	Inscritos   int    `json:"inscritos"`
	Disponibles int    `json:"disponibles"`
}

// CrearCurso es el cuerpo de POST /cursos.
type CrearCurso struct {
	Codigo   string `json:"codigo"`
	Nombre   string `json:"nombre"`
	Creditos int    `json:"creditos"`
	Cupo     int    `json:"cupo"`
}

// Reporte es la respuesta del endpoint costoso GET /cursos/reporte.
type Reporte struct {
	TotalCursos       int     `json:"total_cursos"`
	TotalCupos        int     `json:"total_cupos"`
	TotalInscritos    int     `json:"total_inscritos"`
	OcupacionPromedio float64 `json:"ocupacion_promedio"`
	CursoMasOcupado   string  `json:"curso_mas_ocupado"`
	Huella            string  `json:"huella"`
	CostoIteraciones  int     `json:"costo_iteraciones"`
	DuracionMs        int64   `json:"duracion_ms"`
}
