// ms-cursos: catálogo de cursos con control de cupos.
//
// Este archivo solo arma las piezas, de abajo hacia arriba:
// base de datos → repositorio → fachada → controlador → servidor HTTP,
// y registra la instancia en Consul.
package main

import (
	"context"
	"log"
	"net/http"

	"sd-balanceo/ms-cursos/basedatos"
	"sd-balanceo/ms-cursos/consul"
	"sd-balanceo/ms-cursos/controlador"
	"sd-balanceo/ms-cursos/fachada"
	"sd-balanceo/ms-cursos/repositorio"
	"sd-balanceo/ms-cursos/web"
)

func main() {
	servicio := web.Env("SERVICE_NAME", "ms-cursos")
	puerto := web.EnvInt("PORT", 8080)
	inst := web.NuevaInstancia(servicio)
	log.SetPrefix("[" + inst.ID + "] ")

	ctx := context.Background()

	// 1. Acceso a datos
	pool, err := basedatos.Conectar(ctx, web.Env("DATABASE_URL",
		"postgres://sd:sd@localhost:5432/cursos?sslmode=disable"), 10)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := repositorio.Migrar(ctx, pool); err != nil {
		log.Fatalf("migración: %v", err)
	}
	repo := repositorio.NuevoRepositorioPostgres(pool)

	// 2. Negocio
	fach := fachada.Nueva(repo, web.EnvInt("REPORTE_COSTO", 40000))

	// 3. Presentación
	mux := http.NewServeMux()
	controlador.Nuevo(fach).Registrar(mux)
	inst.Registrar(mux) // /health e /info

	// 4. Registro en Consul
	cliConsul := consul.NuevoCliente(web.Env("CONSUL_ADDR", "http://localhost:8500"))
	if err := cliConsul.RegistrarConReintentos(ctx, consul.Registro{
		ID: inst.ID, Nombre: servicio, Direccion: web.IPLocal(), Puerto: puerto,
		RutaSalud: "/health", Etiquetas: []string{"api", "cursos"},
	}); err != nil {
		log.Fatalf("registro en Consul: %v", err)
	}

	// 5. Servidor (al apagarse, se da de baja en Consul)
	web.Ejecutar(web.NuevoServidor(puerto, inst.Middleware(mux)), func(ctx context.Context) {
		if err := cliConsul.DarDeBaja(ctx, inst.ID); err != nil {
			log.Printf("no se pudo dar de baja en Consul: %v", err)
		}
	})
}
