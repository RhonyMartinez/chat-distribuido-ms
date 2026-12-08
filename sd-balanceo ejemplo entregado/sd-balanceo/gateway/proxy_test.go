package main

import "testing"

func TestBuscarRuta(t *testing.T) {
	g := NuevoGateway("gateway-test", nil, "/api", []Ruta{
		{Prefijo: "/api/cursos", Servicio: "ms-cursos"},
		{Prefijo: "/api/matriculas", Servicio: "ms-matriculas"},
	})
	casos := map[string]string{
		"/api/cursos":                      "ms-cursos",
		"/api/cursos/3":                    "ms-cursos",
		"/api/matriculas/disponibilidad/3": "ms-matriculas",
		"/api/cursosx":                     "",
		"/otra":                            "",
	}
	for ruta, esperado := range casos {
		rt := g.buscar(ruta)
		obtenido := ""
		if rt != nil {
			obtenido = rt.balanceador.Servicio()
		}
		if obtenido != esperado {
			t.Errorf("%s → %q, se esperaba %q", ruta, obtenido, esperado)
		}
	}
}
