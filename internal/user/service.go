package user

import (
	"context"
	"errors"
	"strings"

	"github.com/schh12345/mission2-file_sync/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo      *Repo
	jwtSecret string
}

func NewService(repo *Repo, jwtSecret string) *Service {
	return &Service{repo: repo, jwtSecret: jwtSecret}
}

func (s *Service) Login(ctx context.Context, username, password string) (string, *User, error) {
	u, err := s.repo.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", nil, errors.New("invalid username or password")
	}
	token, err := auth.GenerateToken(s.jwtSecret, u.ID, u.Username, u.Role, u.Department)
	if err != nil {
		return "", nil, err
	}
	return token, u, nil
}

func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	return s.repo.List(ctx)
}
