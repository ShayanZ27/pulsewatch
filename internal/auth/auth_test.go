package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGenerateAndParseToken(t *testing.T) {
	const secret = "test-super-secret-key"

	validToken, err := GenerateToken(secret, User{ID: 42, Role: "user"})
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	expiredClaims := Claims{
		UserID: 42,
		Role:   "user",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
		},
	}
	expiredToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign expired token failed: %v", err)
	}

	unsignedToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, expiredClaims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign unsigned token failed: %v", err)
	}

	tests := []struct {
		name       string
		token      string
		secret     string
		wantErr    bool
		wantUserID int
		wantRole   string
	}{
		{
			name:       "valid token",
			token:      validToken,
			secret:     secret,
			wantErr:    false,
			wantUserID: 42,
			wantRole:   "user",
		},
		{
			name:    "wrong secret",
			token:   validToken,
			secret:  "wrong-secret",
			wantErr: true,
		},
		{
			name:    "malformed token",
			token:   "not.a.valid.jwt",
			secret:  secret,
			wantErr: true,
		},
		{
			name:    "expired token",
			token:   expiredToken,
			secret:  secret,
			wantErr: true,
		},
		{
			name:    "unsigned alg none rejected",
			token:   unsignedToken,
			secret:  secret,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			user, err := ParseToken(tc.secret, tc.token)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (user=%+v)", user)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if user.ID != tc.wantUserID || user.Role != tc.wantRole {
				t.Fatalf("got user %+v, want ID=%d Role=%q", user, tc.wantUserID, tc.wantRole)
			}
		})
	}
}

func TestAuthenticateMiddleware(t *testing.T) {
	const secret = "middleware-secret"
	validToken, err := GenerateToken(secret, User{ID: 7, Role: "admin"})
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	var gotUser User
	var gotOK bool
	protected := Authenticate(secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotOK = UserFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
	}{
		{
			name:       "missing header",
			authHeader: "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "missing Bearer prefix",
			authHeader: validToken,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid token",
			authHeader: "Bearer invalid.token.here",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid token",
			authHeader: "Bearer " + validToken,
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotUser, gotOK = User{}, false
			req := httptest.NewRequest(http.MethodGet, "/monitors", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()

			protected.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK {
				if !gotOK || gotUser.ID != 7 || gotUser.Role != "admin" {
					t.Fatalf("expected user {ID:7 Role:admin} in context, got %+v (ok=%v)", gotUser, gotOK)
				}
			}
		})
	}
}
