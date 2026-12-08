// gateway: API Gateway con enrutamiento por prefijo y balanceo vía Consul.
// La lógica del proxy está en proxy.go.
package main

import (
	"context"
	"log"
	"net/http"

	"sd-balanceo/gateway/consul"
	"sd-balanceo/gateway/web"
)

func main() {
	servicio := web.Env("SERVICE_NAME", "api-gateway")
	puerto := web.EnvInt("PORT", 8080)
	inst := web.NuevaInstancia(servicio)
	log.SetPrefix("[" + inst.ID + "] ")

	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	cliConsul := consul.NuevoCliente(web.Env("CONSUL_ADDR", "http://localhost:8500"))

	gw := NuevoGateway(inst.ID, cliConsul, "/api", []Ruta{
		{Prefijo: "/api/cursos", Servicio: web.Env("CURSOS_SERVICE", "ms-cursos")},
		{Prefijo: "/api/matriculas", Servicio: web.Env("MATRICULAS_SERVICE", "ms-matriculas")},
	})
	gw.Iniciar(ctx)

	mux := http.NewServeMux()
	mux.Handle("/api/", gw)
	inst.Registrar(mux)
	// Para la demo: qué instancias sanas ve este gateway en este momento.
	mux.HandleFunc("GET /gateway/instancias", func(w http.ResponseWriter, r *http.Request) {
		web.JSON(w, http.StatusOK, map[string]any{"gateway": inst.ID, "servicios": gw.Estado()})
	})

	if err := cliConsul.RegistrarConReintentos(ctx, consul.Registro{
		ID: inst.ID, Nombre: servicio, Direccion: web.IPLocal(), Puerto: puerto,
		RutaSalud: "/health", Etiquetas: []string{"gateway"},
	}); err != nil {
		log.Fatalf("registro en Consul: %v", err)
	}

	// El gateway pone X-Gateway; no agrega X-Instance para no pisar la del servicio.
	web.Ejecutar(web.NuevoServidor(puerto, mux), func(ctx context.Context) {
		cancelar()
		if err := cliConsul.DarDeBaja(ctx, inst.ID); err != nil {
			log.Printf("no se pudo dar de baja en Consul: %v", err)
		}
	})
}
