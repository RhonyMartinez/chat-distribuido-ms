package services

import (
	"context"
	"errors"
	"testing"

	"unichat/ms-usuarios/entities"
)

type fakeUserRepository struct {
	users map[string]entities.User
	err   error
}

func (r *fakeUserRepository) Create(_ context.Context, user entities.User) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	if r.users == nil {
		r.users = make(map[string]entities.User)
	}
	if _, exists := r.users[user.Username]; exists {
		return false, nil
	}
	r.users[user.Username] = user
	return true, nil
}

func (r *fakeUserRepository) Find(_ context.Context, username string) (entities.User, bool, error) {
	if r.err != nil {
		return entities.User{}, false, r.err
	}
	user, found := r.users[username]
	return user, found, nil
}

func TestRegisterAndFindUseSharedRepositoryContract(t *testing.T) {
	repository := &fakeUserRepository{}
	service := NewUserService(repository)
	created, ok, err := service.Register(context.Background(), " ana ")
	if err != nil || !ok || created.Username != "ana" {
		t.Fatalf("register = %#v, %v, %v", created, ok, err)
	}
	if _, ok, err := service.Register(context.Background(), "ana"); err != nil || ok {
		t.Fatalf("duplicate registration = ok %v, err %v; want false, nil", ok, err)
	}
	found, ok, err := service.Find(context.Background(), "ana")
	if err != nil || !ok || found.Username != "ana" {
		t.Fatalf("find = %#v, %v, %v", found, ok, err)
	}
}

func TestRegisterAndFindReturnRepositoryErrors(t *testing.T) {
	repository := &fakeUserRepository{err: errors.New("Redis unavailable")}
	service := NewUserService(repository)
	if _, _, err := service.Register(context.Background(), "ana"); err == nil {
		t.Fatal("Register returned nil error when repository failed")
	}
	if _, _, err := service.Find(context.Background(), "ana"); err == nil {
		t.Fatal("Find returned nil error when repository failed")
	}
}
