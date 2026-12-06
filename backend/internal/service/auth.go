package service

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"factiq/internal/auth"
	"factiq/internal/domain"
)

var (
	// ErrInvalidCredentials covers both unknown users and wrong passwords.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrBusy means too many password checks are already running.
	ErrBusy = errors.New("too many concurrent logins")
)

// maxHashWait is how long a login queues for a password-hashing slot.
const maxHashWait = 5 * time.Second

// TokenIssuer creates access tokens.
type TokenIssuer interface {
	Issue(user domain.User) (string, error)
}

type Auth struct {
	accounts AccountRepository
	tokens   TokenIssuer
	// hashSlots caps concurrent password hashing, which is deliberately
	// expensive, so that a flood of logins cannot occupy every CPU.
	hashSlots chan struct{}
}

func NewAuth(accounts AccountRepository, tokens TokenIssuer) *Auth {
	slots := max(1, runtime.GOMAXPROCS(0)/2)
	return &Auth{accounts: accounts, tokens: tokens, hashSlots: make(chan struct{}, slots)}
}

// Login verifies the credentials and returns a token with the user profile.
func (s *Auth) Login(ctx context.Context, req domain.LoginRequest) (domain.LoginResponse, error) {
	account, err := s.accounts.FindByUsername(ctx, req.Username)
	found := err == nil
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.LoginResponse{}, fmt.Errorf("find account: %w", err)
	}
	valid, err := s.checkPassword(ctx, account.PasswordHash, found, req.Password)
	if err != nil {
		return domain.LoginResponse{}, err
	}
	if !valid {
		return domain.LoginResponse{}, ErrInvalidCredentials
	}
	token, err := s.tokens.Issue(account.User)
	if err != nil {
		return domain.LoginResponse{}, err
	}
	return domain.LoginResponse{Token: token, User: domain.NewProfile(account.User)}, nil
}

// checkPassword verifies password while holding a hashing slot. An unknown
// account costs the same as a known one.
func (s *Auth) checkPassword(ctx context.Context, hash string, found bool, password string) (bool, error) {
	wait, cancel := context.WithTimeout(ctx, maxHashWait)
	defer cancel()
	select {
	case s.hashSlots <- struct{}{}:
		defer func() { <-s.hashSlots }()
	case <-wait.Done():
		return false, ErrBusy
	}

	if !found {
		auth.VerifyDummyPassword(password)
		return false, nil
	}
	return auth.VerifyPassword(hash, password), nil
}
