package config

import "os"

type Route struct {
	Prefix  string
	Service string
}

func Routes() []Route {
	return []Route{
		{Prefix: "/api/usuarios", Service: "ms-usuarios"},
		{Prefix: "/api/salas", Service: "ms-salas"},
		{Prefix: "/api/historial", Service: "ms-historial"},
		{Prefix: "/ws", Service: "chat-server"},
	}
}

func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
