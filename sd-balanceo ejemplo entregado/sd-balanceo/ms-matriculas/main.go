// ms-matriculas: registra matrículas y orquesta la reserva de cupos en ms-cursos.
//
// Este archivo solo arma las piezas, de abajo hacia arriba:
// base de datos → repositorio, Consul → cliente de ms-cursos,
// ambos → fachada → controlador → servidor HTTP.
package main

import (
	"context"
	"log"
	"net/http"

	"sd-balanceo/ms-matriculas/basedatos"
	"sd-balanceo/ms-matriculas/cliente"
	"sd-balanceo/ms-matriculas/consul"
	"sd-balanceo/ms-matriculas/controlador"
	"sd-balanceo/ms-matriculas/fachada"
	"sd-balanceo/ms-matriculas/repositorio"
	"sd-balanceo/ms-matriculas/web"
)

func main() {
	servicio := web.Env("SERVICE_NAME", "ms-matriculas")
	puerto := web.EnvInt("PORT", 8080)
	inst := web.NuevaInstancia(servicio)
	log.SetPrefix("[" + inst.ID + "] ")

	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	cliConsul := consul.NuevoCliente(web.Env("CONSUL_ADDR", "http://localhost:8500"))

	// 1a. Acceso a datos propios
	pool, err := basedatos.Conectar(ctx, web.Env("DATABASE_URL",
		"postgres://sd:sd@localhost:5432/matriculas?sslmode=disable"), 10)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := repositorio.Migrar(ctx, pool); err != nil {
		log.Fatalf("migración: %v", err)
	}
	repo := repositorio.NuevoRepositorioPostgres(pool)

	// 1b. Acceso a datos remotos: ms-cursos vía Consul
	balCursos := consul.NuevoBalanceador(cliConsul, web.Env("CURSOS_SERVICE", "ms-cursos"))
	go balCursos.Observar(ctx)
	cursos := cliente.NuevoCursosHTTP(balCursos)

	// 2. Negocio
	fach := fachada.Nueva(repo, cursos)

	// 3. Presentación
	mux := http.NewServeMux()
	controlador.Nuevo(fach).Registrar(mux)
	inst.Registrar(mux) // /health e /info

	// 4. Registro en Consul
	if err := cliConsul.RegistrarConReintentos(ctx, consul.Registro{
		ID: inst.ID, Nombre: servicio, Direccion: web.IPLocal(), Puerto: puerto,
		RutaSalud: "/health", Etiquetas: []string{"api", "matriculas"},
	}); err != nil {
		log.Fatalf("registro en Consul: %v", err)
	}

	// 5. Servidor (al apagarse, se da de baja en Consul)
	web.Ejecutar(web.NuevoServidor(puerto, inst.Middleware(mux)), func(ctx context.Context) {
		cancelar()
		if err := cliConsul.DarDeBaja(ctx, inst.ID); err != nil {
			log.Printf("no se pudo dar de baja en Consul: %v", err)
		}
	})
}
