package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"airboard/apierror"
	"airboard/config"
	"airboard/emaildomain"
	"airboard/models"

	"github.com/gin-gonic/gin"
)

// La session d'un compte dont le domaine n'est pas autorisé est refusée par RequireAuth.
func TestRequireAuthRejectsEmailDomainNotAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	am := newTestAuthMiddleware()

	for _, tc := range []struct {
		name         string
		emailAllowed bool
		wantStatus   int
	}{
		{"allowed domain passes", true, http.StatusOK},
		{"refused domain is rejected", false, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			am.userCache = newUserStatusCache(time.Minute, func(context.Context, uint) (userStatus, error) {
				return userStatus{Role: "user", IsActive: true, EmailAllowed: tc.emailAllowed}, nil
			})
			r := gin.New()
			r.GET("/x", am.RequireAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })

			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req.Header.Set("Authorization", "Bearer "+signTestToken(t, testSecret, baseClaims(tokenTypeAccess)))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", w.Code, tc.wantStatus, w.Body.String())
			}
			if !tc.emailAllowed {
				var body models.ErrorResponse
				_ = json.Unmarshal(w.Body.Bytes(), &body)
				if body.Code != apierror.CodeEmailDomainNotAllowed {
					t.Fatalf("code = %q, want %q", body.Code, apierror.CodeEmailDomainNotAllowed)
				}
			}
		})
	}
}

// Les headers SSO d'une adresse hors domaine ne créent ni ne mettent à jour de compte.
func TestDetectSSORejectsEmailDomainNotAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.SSO.Enabled = true
	cfg.SSO.ProxySecret = "proxy-secret"
	// pas de base : le refus doit venir avant toute écriture
	m := &SSOMiddleware{config: cfg, emailDomains: emaildomain.Fixed("exemple.ma")}

	r := gin.New()
	r.Use(m.DetectSSO())
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-authentik-email", "xx@example.com")
	req.Header.Set("X-authentik-username", "xx")
	req.Header.Set(SSOProxySecretHeader, "proxy-secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (%s)", w.Code, w.Body.String())
	}
}
