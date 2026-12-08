package services

import "os"

func InstanceID() string {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		return "chat-server"
	}
	return instance
}

func Port() string {
	port := os.Getenv("PORT")
	if port == "" {
		return "8080"
	}
	return port
}
