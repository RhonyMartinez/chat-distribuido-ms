package services

import (
	"os"
	"testing"
	"time"
)

func TestRedisURL(t *testing.T) {
	address, password, db := RedisURL("redis://:secreto@redis.local:6380/2")
	if address != "redis.local:6380" {
		t.Fatalf("dirección inesperada: %s", address)
	}
	if password != "secreto" {
		t.Fatalf("contraseña inesperada: %s", password)
	}
	if db != 2 {
		t.Fatalf("base inesperada: %d", db)
	}
}

func TestRedisURLPorDefecto(t *testing.T) {
	address, password, db := RedisURL("")
	if address != "redis:6379" || password != "" || db != 0 {
		t.Fatalf("configuración inesperada: %s %q %d", address, password, db)
	}
}

func TestRedisPubSubEntreDosInstancias(t *testing.T) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL no configurado")
	}

	broker1 := NewRedisBroker(redisURL)
	broker2 := NewRedisBroker(redisURL)
	defer broker1.Close()
	defer broker2.Close()

	if err := broker1.Ping(); err != nil {
		t.Fatalf("Redis 1 no disponible: %v", err)
	}
	if err := broker2.Ping(); err != nil {
		t.Fatalf("Redis 2 no disponible: %v", err)
	}

	recibidos1 := make(chan []byte, 1)
	recibidos2 := make(chan []byte, 1)
	if err := broker1.Subscribe("prueba", func(payload []byte) { recibidos1 <- payload }); err != nil {
		t.Fatalf("suscripción 1 falló: %v", err)
	}
	if err := broker2.Subscribe("prueba", func(payload []byte) { recibidos2 <- payload }); err != nil {
		t.Fatalf("suscripción 2 falló: %v", err)
	}

	time.Sleep(50 * time.Millisecond)
	payload := []byte(`{"eventId":"prueba-1","mensaje":"hola"}`)
	if err := broker1.Publish("prueba", payload); err != nil {
		t.Fatalf("publicación falló: %v", err)
	}

	for nombre, canal := range map[string]<-chan []byte{"instancia-1": recibidos1, "instancia-2": recibidos2} {
		select {
		case recibido := <-canal:
			if string(recibido) != string(payload) {
				t.Fatalf("%s recibió %q, esperaba %q", nombre, recibido, payload)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s no recibió el mensaje", nombre)
		}
	}
}

func TestRedisPresenciaYTypingTTL(t *testing.T) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL no configurado")
	}

	broker := NewRedisBroker(redisURL)
	defer broker.Close()

	if err := broker.RenovarPresencia("ana", "chat-server-1"); err != nil {
		t.Fatalf("presencia falló: %v", err)
	}
	presencias, err := broker.Presencias()
	if err != nil {
		t.Fatalf("listar presencia falló: %v", err)
	}
	presente := false
	for _, usuario := range presencias {
		if usuario == "ana" {
			presente = true
		}
	}
	if !presente {
		t.Fatal("Ana no aparece como usuario en línea")
	}

	if err := broker.MarcarEscribiendo("sala-1", "ana"); err != nil {
		t.Fatalf("typing falló: %v", err)
	}
	escribiendo, err := broker.EstaEscribiendo("sala-1", "ana")
	if err != nil {
		t.Fatalf("consulta typing falló: %v", err)
	}
	if !escribiendo {
		t.Fatal("Ana debía aparecer como escribiendo")
	}
}
