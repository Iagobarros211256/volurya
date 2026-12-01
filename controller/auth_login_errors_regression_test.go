package controller

import (
	"api/models"
	"api/usecase"
	"errors"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Simula uma falha real de consulta ao banco de usuarios.
type failingUserLookupRepo struct {
	*mockUserRepo
}

func (r *failingUserLookupRepo) GetByEmail(string) (*models.User, error) {
	return nil, errors.New("simulated database lookup failure")
}

// Simula uma falha ao persistir o refresh token.
type failingRefreshTokenCreateRepo struct {
	*mockRefreshTokenRepo
}

func (r *failingRefreshTokenCreateRepo) Create(
	int,
	string,
	time.Time,
) error {
	return errors.New("simulated refresh token persistence failure")
}

func regressionUserRepo(t *testing.T) *mockUserRepo {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword(
		[]byte("correctPassword123"),
		bcrypt.MinCost,
	)
	if err != nil {
		t.Fatalf("generate password hash: %v", err)
	}

	return &mockUserRepo{
		users: map[string]*models.User{
			"test@example.com": {
				ID:       1,
				Email:    "test@example.com",
				Password: string(hash),
				Role:     "user",
			},
		},
	}
}

func TestLogin_InvalidCredentialsUsesSentinel(t *testing.T) {
	ctrl := setupAuthController()

	_, _, err := ctrl.authUsecase.Login(
		"missing@example.com",
		"correctPassword123",
	)

	if !errors.Is(err, usecase.ErrInvalidCredentials) {
		t.Fatalf(
			"expected ErrInvalidCredentials, got %v",
			err,
		)
	}
}

func TestLogin_UserLookupFailureIsInternalError(t *testing.T) {
	users := &failingUserLookupRepo{
		mockUserRepo: regressionUserRepo(t),
	}

	ctrl := NewAuthController(
		usecase.NewAuthUsecase(users, newMockRefreshRepo()),
	)

	w := performRequest(
		ctrl,
		http.MethodPost,
		"/api/login",
		LoginRequest{
			Email:    "test@example.com",
			Password: "correctPassword123",
		},
		ctrl.Login,
	)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf(
			"database failure: expected 500, got %d",
			w.Code,
		)
	}
}

func TestLogin_RefreshTokenPersistenceFailureIsInternalError(
	t *testing.T,
) {
	users := regressionUserRepo(t)

	tokens := &failingRefreshTokenCreateRepo{
		mockRefreshTokenRepo: newMockRefreshRepo(),
	}

	ctrl := NewAuthController(
		usecase.NewAuthUsecase(users, tokens),
	)

	w := performRequest(
		ctrl,
		http.MethodPost,
		"/api/login",
		LoginRequest{
			Email:    "test@example.com",
			Password: "correctPassword123",
		},
		ctrl.Login,
	)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf(
			"token persistence failure: expected 500, got %d",
			w.Code,
		)
	}
}
