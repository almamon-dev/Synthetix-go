package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTLifecycle(t *testing.T) {
	svc := NewService("super-secret-test-key-32-characters", 15*time.Minute, 24*time.Hour)
	userID := uuid.New()

	token, exp, err := svc.GenerateAccessToken(userID, "admin@acme.test")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if exp.Before(time.Now()) {
		t.Fatal("expected expiration in the future")
	}

	claims, err := svc.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims.UserID != userID.String() || claims.Email != "admin@acme.test" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	adminID := uuid.New()
	impToken, _, err := svc.GenerateImpersonationToken(userID, "owner@tenant.test", adminID, 15*time.Minute)
	if err != nil {
		t.Fatalf("generate impersonation token: %v", err)
	}
	impClaims, err := svc.ParseAccessToken(impToken)
	if err != nil || impClaims.ImpersonatedBy != adminID.String() {
		t.Fatalf("unexpected impersonation claims: %+v, err=%v", impClaims, err)
	}
}

