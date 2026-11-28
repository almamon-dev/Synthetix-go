package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	CtxUserIDKey         = "user_id"
	CtxUserEmailKey      = "user_email"
	CtxTenantIDKey       = "tenant_id"
	CtxPermissionsKey    = "permissions"
	CtxEnabledModulesKey = "enabled_modules"
)

// Claims defines the JWT access token payload.
type Claims struct {
	UserID         string `json:"uid"`
	Email          string `json:"email"`
	ImpersonatedBy string `json:"impersonated_by,omitempty"`
	jwt.RegisteredClaims
}

// Service handles JWT signing/verification and password hashing.
type Service struct {
	accessSecret []byte
	accessTTL    time.Duration
	refreshTTL   time.Duration
}

// NewService constructs an authentication service.
func NewService(accessSecret string, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{
		accessSecret: []byte(accessSecret),
		accessTTL:    accessTTL,
		refreshTTL:   refreshTTL,
	}
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}

// VerifyPassword compares a bcrypt hash with a plaintext password.
func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateAccessToken issues a signed JWT access token for a user.
func (s *Service) GenerateAccessToken(userID uuid.UUID, email string) (string, time.Time, error) {
	return s.generateToken(userID, email, "", s.accessTTL)
}

// GenerateImpersonationToken issues a short-lived (15m) JWT token for platform admin impersonation.
func (s *Service) GenerateImpersonationToken(targetUserID uuid.UUID, targetEmail string, adminUserID uuid.UUID, ttl time.Duration) (string, time.Time, error) {
	return s.generateToken(targetUserID, targetEmail, adminUserID.String(), ttl)
}

func (s *Service) generateToken(userID uuid.UUID, email, impersonatedBy string, ttl time.Duration) (string, time.Time, error) {
	now := time.Now().UTC()
	exp := now.Add(ttl)
	claims := Claims{
		UserID:         userID.String(),
		Email:          email,
		ImpersonatedBy: impersonatedBy,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "synthetix-erp",
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(s.accessSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, exp, nil
}

// ParseAccessToken validates a JWT access token and returns its claims.
func (s *Service) ParseAccessToken(tokenString string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.accessSecret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid access token")
	}
	return claims, nil
}

// GenerateRefreshToken creates a random opaque refresh token, its SHA-256 hash, and expiry.
func (s *Service) GenerateRefreshToken() (raw string, hash string, expiresAt time.Time, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", time.Time{}, err
	}
	raw = hex.EncodeToString(buf)
	hash = HashToken(raw)
	expiresAt = time.Now().UTC().Add(s.refreshTTL)
	return raw, hash, expiresAt, nil
}

// HashToken hashes an opaque token using SHA-256 for safe database storage.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// UserIDFromContext extracts the authenticated user UUID from Gin context.
func UserIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(CtxUserIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// TenantIDFromContext extracts the resolved tenant UUID from Gin context.
func TenantIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(CtxTenantIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

