// Package repositorio es el acceso a los datos propios de ms-matriculas (PostgreSQL).
package repositorio

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"sd-balanceo/ms-matriculas/modelo"
)

// Repositorio es el contrato de acceso a los datos propios del servicio.
type Repositorio interface {
	Crear(ctx context.Context, m modelo.Matricula) (modelo.Matricula, error)
	Existe(ctx context.Context, codigoEstudiante string, cursoID int64, periodo string) (bool, error)
	ListarPorEstudiante(ctx context.Context, codigoEstudiante string) ([]modelo.Matricula, error)
}

// RepositorioPostgres implementa Repositorio sobre PostgreSQL.
type RepositorioPostgres struct {
	pool *pgxpool.Pool
}

// NuevoRepositorioPostgres crea el repositorio.
func NuevoRepositorioPostgres(pool *pgxpool.Pool) *RepositorioPostgres {
	return &RepositorioPostgres{pool: pool}
}

func (r *RepositorioPostgres) Crear(ctx context.Context, m modelo.Matricula) (modelo.Matricula, error) {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO matriculas (codigo_estudiante, curso_id, periodo)
		 VALUES ($1, $2, $3) RETURNING id, creada_en`,
		m.CodigoEstudiante, m.CursoID, m.Periodo).Scan(&m.ID, &m.CreadaEn)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return modelo.Matricula{}, modelo.ErrDuplicada
	}
	return m, err
}

func (r *RepositorioPostgres) Existe(ctx context.Context, codigo string, cursoID int64, periodo string) (bool, error) {
	var existe bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM matriculas
		 WHERE codigo_estudiante = $1 AND curso_id = $2 AND periodo = $3)`,
		codigo, cursoID, periodo).Scan(&existe)
	return existe, err
}

func (r *RepositorioPostgres) ListarPorEstudiante(ctx context.Context, codigo string) ([]modelo.Matricula, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, codigo_estudiante, curso_id, periodo, creada_en
		 FROM matriculas WHERE codigo_estudiante = $1 ORDER BY periodo, curso_id`, codigo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []modelo.Matricula
	for rows.Next() {
		var m modelo.Matricula
		if err := rows.Scan(&m.ID, &m.CodigoEstudiante, &m.CursoID, &m.Periodo, &m.CreadaEn); err != nil {
			return nil, err
		}
		lista = append(lista, m)
	}
	return lista, rows.Err()
}

// Migrar crea la tabla (con advisory lock, porque arrancan varias instancias).
func Migrar(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(2002)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS matriculas (
			id                BIGSERIAL PRIMARY KEY,
			codigo_estudiante TEXT        NOT NULL,
			curso_id          BIGINT      NOT NULL,
			periodo           TEXT        NOT NULL,
			creada_en         TIMESTAMPTZ NOT NULL DEFAULT now(),
			UNIQUE (codigo_estudiante, curso_id, periodo)
		)`); err != nil {
		return fmt.Errorf("creando tabla matriculas: %w", err)
	}
	return tx.Commit(ctx)
}
