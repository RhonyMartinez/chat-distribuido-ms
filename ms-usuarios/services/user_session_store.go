package services

import "context"

type UserSessionStore interface {
	Claim(ctx context.Context, username, sessionID string) (bool, error)
	Release(ctx context.Context, username, sessionID string) error
}
