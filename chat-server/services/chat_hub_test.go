package services

import "testing"

func TestChatHubRegistraEliminaYCuentaClientes(t *testing.T) {
	hub := NewChatHub()
	cliente := &Cliente{Sala: "sala-1", Usuario: "ana"}

	hub.Registrar(cliente)
	if got := hub.Contar("sala-1"); got != 1 {
		t.Fatalf("se esperaba 1 cliente, se obtuvo %d", got)
	}

	hub.Eliminar(cliente)
	if got := hub.Contar("sala-1"); got != 0 {
		t.Fatalf("se esperaba 0 clientes, se obtuvo %d", got)
	}
}
