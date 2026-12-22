package middleware

import (
	"aura/config"
	routes_auth "aura/routing/auth"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/argon2id"
	"github.com/go-chi/jwtauth/v5"
)

// Sonarr and Radarr send the API key as the Basic Auth password
func TestAuthenticatorWebhooks(t *testing.T) {
	previousConfig, previousToken := config.Current, routes_auth.TokenAuth
	t.Cleanup(func() { config.Current, routes_auth.TokenAuth = previousConfig, previousToken })
	t.Setenv(config.DisableAuthEnv, "")
	hash, err := argon2id.CreateHash("test-key", argon2id.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	config.Current.Auth.Enabled = true
	config.Current.Auth.APIKeyHash = hash
	routes_auth.TokenAuth = jwtauth.New("HS256", []byte("test"), nil)

	handler := Authenticator(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, path := range []string{"/api/sonarr/webhook", "/api/radarr/webhook"} {
		for password, want := range map[string]int{"": http.StatusUnauthorized, "wrong": http.StatusUnauthorized, "test-key": http.StatusOK} {
			r := httptest.NewRequest(http.MethodPost, path+"?library=Movies", nil)
			if password != "" {
				r.SetBasicAuth("radarr", password)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != want {
				t.Errorf("%s with password %q = %d, want %d", path, password, w.Code, want)
			}
		}
	}
}
