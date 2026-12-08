// Package repositorio es la capa de acceso a datos de ms-cursos (PostgreSQL).
// Es la única capa que conoce SQL.
package repositorio

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"sd-balanceo/ms-cursos/modelo"
)

// Repositorio es el contrato de la capa de acceso a datos. La fachada
// depende de esta interfaz, no de PostgreSQL (así se prueba con un falso).
type Repositorio interface {
	Listar(ctx context.Context) ([]modelo.Curso, error)
	Obtener(ctx context.Context, id int64) (modelo.Curso, error)
	Crear(ctx context.Context, c modelo.Curso) (modelo.Curso, error)
	ReservarCupo(ctx context.Context, id int64) (modelo.Curso, error)
	LiberarCupo(ctx context.Context, id int64) (modelo.Curso, error)
}

// RepositorioPostgres implementa Repositorio sobre PostgreSQL.
type RepositorioPostgres struct {
	pool *pgxpool.Pool
}

// NuevoRepositorioPostgres crea el repositorio.
func NuevoRepositorioPostgres(pool *pgxpool.Pool) *RepositorioPostgres {
	return &RepositorioPostgres{pool: pool}
}

const columnas = "id, codigo, nombre, creditos, cupo, inscritos"

func escanear(row pgx.Row) (modelo.Curso, error) {
	var c modelo.Curso
	err := row.Scan(&c.ID, &c.Codigo, &c.Nombre, &c.Creditos, &c.Cupo, &c.Inscritos)
	return c, err
}

func (r *RepositorioPostgres) Listar(ctx context.Context) ([]modelo.Curso, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+columnas+" FROM cursos ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []modelo.Curso
	for rows.Next() {
		c, err := escanear(rows)
		if err != nil {
			return nil, err
		}
		lista = append(lista, c)
	}
	return lista, rows.Err()
}

func (r *RepositorioPostgres) Obtener(ctx context.Context, id int64) (modelo.Curso, error) {
	c, err := escanear(r.pool.QueryRow(ctx, "SELECT "+columnas+" FROM cursos WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelo.Curso{}, modelo.ErrNoEncontrado
	}
	return c, err
}

func (r *RepositorioPostgres) Crear(ctx context.Context, c modelo.Curso) (modelo.Curso, error) {
	creado, err := escanear(r.pool.QueryRow(ctx,
		`INSERT INTO cursos (codigo, nombre, creditos, cupo)
		 VALUES ($1, $2, $3, $4) RETURNING `+columnas,
		c.Codigo, c.Nombre, c.Creditos, c.Cupo))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return modelo.Curso{}, modelo.ErrCodigoDuplicado
	}
	return creado, err
}

// ReservarCupo incrementa los inscritos de forma atómica: la condición
// "inscritos < cupo" va en el mismo UPDATE, así dos instancias de
// ms-cursos nunca sobrevenden un curso aunque atiendan en paralelo.
func (r *RepositorioPostgres) ReservarCupo(ctx context.Context, id int64) (modelo.Curso, error) {
	c, err := escanear(r.pool.QueryRow(ctx,
		`UPDATE cursos SET inscritos = inscritos + 1
		 WHERE id = $1 AND inscritos < cupo RETURNING `+columnas, id))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, errObt := r.Obtener(ctx, id); errObt != nil {
			return modelo.Curso{}, errObt
		}
		return modelo.Curso{}, modelo.ErrSinCupo
	}
	return c, err
}

// LiberarCupo revierte una reserva (compensación desde ms-matriculas).
func (r *RepositorioPostgres) LiberarCupo(ctx context.Context, id int64) (modelo.Curso, error) {
	c, err := escanear(r.pool.QueryRow(ctx,
		`UPDATE cursos SET inscritos = inscritos - 1
		 WHERE id = $1 AND inscritos > 0 RETURNING `+columnas, id))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, errObt := r.Obtener(ctx, id); errObt != nil {
			return modelo.Curso{}, errObt
		}
		return modelo.Curso{}, modelo.ErrSinInscritos
	}
	return c, err
}

// Migrar crea la tabla y carga los datos semilla. Usa un advisory lock
// porque varias instancias arrancan a la vez contra la misma base.
func Migrar(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1001)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS cursos (
			id        BIGSERIAL PRIMARY KEY,
			codigo    TEXT NOT NULL UNIQUE,
			nombre    TEXT NOT NULL,
			creditos  INT  NOT NULL CHECK (creditos BETWEEN 1 AND 10),
			cupo      INT  NOT NULL CHECK (cupo > 0),
			inscritos INT  NOT NULL DEFAULT 0 CHECK (inscritos >= 0 AND inscritos <= cupo)
		)`); err != nil {
		return fmt.Errorf("creando tabla cursos: %w", err)
	}
	for _, s := range semilla {
		if _, err := tx.Exec(ctx,
			`INSERT INTO cursos (codigo, nombre, creditos, cupo) VALUES ($1, $2, $3, $4)
			 ON CONFLICT (codigo) DO NOTHING`,
			s.Codigo, s.Nombre, s.Creditos, s.Cupo); err != nil {
			return fmt.Errorf("cargando semilla: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// CodigoCursoCarga identifica el curso con cupo enorme que usan las
// pruebas de carga para crear matrículas sin agotar cupos.
const CodigoCursoCarga = "SD-LAB-CARGA"

var semilla = []modelo.Curso{
	{Codigo: "SIS-101", Nombre: "Introducción a la Informática", Creditos: 3, Cupo: 40},
	{Codigo: "SIS-201", Nombre: "Programación Orientada a Objetos", Creditos: 4, Cupo: 35},
	{Codigo: "SIS-202", Nombre: "Estructuras de Datos I", Creditos: 4, Cupo: 35},
	{Codigo: "SIS-301", Nombre: "Bases de Datos I", Creditos: 4, Cupo: 30},
	{Codigo: "SIS-302", Nombre: "Ingeniería del Software I", Creditos: 3, Cupo: 30},
	{Codigo: "SIS-401", Nombre: "Sistemas Operativos", Creditos: 4, Cupo: 30},
	{Codigo: "SIS-402", Nombre: "Redes de Computadores", Creditos: 3, Cupo: 30},
	{Codigo: "SIS-501", Nombre: "Sistemas Distribuidos", Creditos: 4, Cupo: 25},
	{Codigo: "SIS-502", Nombre: "Laboratorio de Sistemas Distribuidos", Creditos: 2, Cupo: 25},
	{Codigo: "SIS-601", Nombre: "Inteligencia Artificial", Creditos: 3, Cupo: 25},
	{Codigo: CodigoCursoCarga, Nombre: "Curso de pruebas de carga", Creditos: 1, Cupo: 1000000},
}
