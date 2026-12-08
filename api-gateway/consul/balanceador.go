package consul

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

var ErrSinInstancias = errors.New("no hay instancias sanas disponibles")

type Balanceador struct {
	service string
	client  *Cliente

	mu        sync.RWMutex
	instances []Instancia
	next      atomic.Uint64
}

func NuevoBalanceador(client *Cliente, service string) *Balanceador {
	return &Balanceador{client: client, service: service}
}

func (b *Balanceador) Servicio() string {
	return b.service
}

func (b *Balanceador) Observar(ctx context.Context) {
	var index uint64
	for ctx.Err() == nil {
		instances, nextIndex, err := b.client.InstanciasSanas(ctx, b.service, index)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("Consul: consulta de %s falló: %v", b.service, err)
			if !esperar(ctx, time.Second) {
				return
			}
			continue
		}
		if nextIndex < index {
			index = 0
		} else {
			index = nextIndex
		}
		b.actualizar(instances)
		if index == 0 && !esperar(ctx, time.Second) {
			return
		}
	}
}

func (b *Balanceador) Siguiente() (Instancia, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if len(b.instances) == 0 {
		return Instancia{}, fmt.Errorf("%s: %w", b.service, ErrSinInstancias)
	}
	position := (b.next.Add(1) - 1) % uint64(len(b.instances))
	return b.instances[position], nil
}

func (b *Balanceador) Instancias() []Instancia {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]Instancia(nil), b.instances...)
}

func (b *Balanceador) actualizar(instances []Instancia) {
	b.mu.Lock()
	changed := !iguales(b.instances, instances)
	b.instances = append([]Instancia(nil), instances...)
	b.mu.Unlock()
	if changed {
		ids := make([]string, len(instances))
		for i, instance := range instances {
			ids[i] = instance.ID
		}
		log.Printf("Consul: instancias sanas de %s: %v", b.service, ids)
	}
}

func (b *Balanceador) fijar(instances []Instancia) {
	b.actualizar(instances)
}

func esperar(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func iguales(a, b []Instancia) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
