package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	
	"github.com/ShayanZ27/pulsewatch/internal/httpx"
	"github.com/golang-jwt/jwt/v5"
)

type User struct {
    ID 				string			`json:"id"`
	Email 			string			`json:"email"`
	PasswordHash 	string			`json:"-"`
    Role 			string			`json:"role"`
}

var ErrEmailExists = errors.New("email already registered")
var ErrInvalidCredentials = errors.New("invalid email or password")

type Claims struct {
    UserID string `json:"user_id"`
    Role   string `json:"role"`
    jwt.RegisteredClaims
}

func GenerateToken(secret string, user User) (string, error) {
	now := time.Now()
	claims := Claims {
		UserID: user.ID,
		Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ParseToken(secret, tokenStr string) (User, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(
		tokenStr,
		&claims,
		func(t *jwt.Token) (any, error) {
			return []byte(secret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)

	if err != nil {
		return User{}, fmt.Errorf("parse token: %w", err)
	}

	return User{
		ID: claims.UserID,
		Role: claims.Role,
	}, nil
}

type ctxKey string
const userKey ctxKey = "auth_user"

func UserFromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey).(User)
	return u, ok
}

func Authenticate(secret string) func(http.Handler) http.Handler {
	return func (next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			token, found := strings.CutPrefix(header, "Bearer ")
			if !found {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorised")
				return
			}

			user, err := ParseToken(secret, token)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorised")
				return
			}

			ctx := context.WithValue(r.Context(), userKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
