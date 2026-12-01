package auth

import (
	"testing"
	"time"
)

func TestGenerateRefreshToken_UniqueWithinSameSecond(t *testing.T) {
	const userID = 987654

	for attempt := 0; attempt < 10; attempt++ {
		before := time.Now().Unix()

		first, _, err := GenerateRefreshToken(
			userID, "user", 7*24*time.Hour,
		)
		if err != nil {
			t.Fatalf("first token: %v", err)
		}

		second, _, err := GenerateRefreshToken(
			userID, "user", 7*24*time.Hour,
		)
		if err != nil {
			t.Fatalf("second token: %v", err)
		}

		after := time.Now().Unix()

		// Ignore uma tentativa que cruzou o limite de segundo.
		if before != after {
			continue
		}

		if first == second {
			t.Fatal("two refresh tokens generated in the same second are identical")
		}

		return
	}

	t.Fatal("could not complete a same-second comparison")
}

func TestGenerateRefreshToken_HasJTI(t *testing.T) {
	token, _, err := GenerateRefreshToken(
		987654, "user", 7*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("generate refresh token: %v", err)
	}

	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("validate refresh token: %v", err)
	}

	if claims.ID == "" {
		t.Fatal("refresh token must contain a unique JWT ID (jti)")
	}
}
