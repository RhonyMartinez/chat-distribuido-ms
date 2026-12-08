package services

import "testing"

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
