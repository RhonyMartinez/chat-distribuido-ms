package config

import "os"

type Route struct {
	Prefix   string
	Env      string
	Fallback string
}

func Routes() []Route {
	return []Route{
		{Prefix: "/api/usuarios", Env: "USERS_URLS", Fallback: "http://ms-usuarios-1:8080"},
		{Prefix: "/api/salas", Env: "ROOMS_URLS", Fallback: "http://ms-salas:8080"},
		{Prefix: "/api/historial", Env: "HISTORY_URLS", Fallback: "http://ms-historial:8080"},
		{Prefix: "/ws", Env: "CHAT_URLS", Fallback: "http://chat-server-1:8080"},
	}
}

func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func InstanceID() string {
	return Env("INSTANCE_ID", "api-gateway")
}
