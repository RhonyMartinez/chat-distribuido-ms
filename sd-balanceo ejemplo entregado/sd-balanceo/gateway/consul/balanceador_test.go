package consul

import (
	"errors"
	"testing"
)

func TestRoundRobinReparteParejo(t *testing.T) {
	b := NuevoBalanceador(nil, "ms-cursos")
	b.fijar([]Instancia{{ID: "cursos-1"}, {ID: "cursos-2"}, {ID: "cursos-3"}})

	conteo := map[string]int{}
	for i := 0; i < 300; i++ {
		inst, err := b.Siguiente()
		if err != nil {
			t.Fatal(err)
		}
		conteo[inst.ID]++
	}
	for id, n := range conteo {
		if n != 100 {
			t.Errorf("%s recibió %d peticiones, se esperaban 100", id, n)
		}
	}
}

func TestSinInstancias(t *testing.T) {
	b := NuevoBalanceador(nil, "ms-cursos")
	if _, err := b.Siguiente(); !errors.Is(err, ErrSinInstancias) {
		t.Fatalf("se esperaba ErrSinInstancias, se obtuvo %v", err)
	}
}

func TestCaidaDeInstancia(t *testing.T) {
	b := NuevoBalanceador(nil, "ms-cursos")
	b.fijar([]Instancia{{ID: "cursos-1"}, {ID: "cursos-2"}})
	b.fijar([]Instancia{{ID: "cursos-2"}}) // Consul reporta caída de cursos-1
	for i := 0; i < 10; i++ {
		inst, _ := b.Siguiente()
		if inst.ID != "cursos-2" {
			t.Fatalf("se envió tráfico a %s, que ya no está sana", inst.ID)
		}
	}
}
