package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Une liste de domaines invalide est refusée avant toute lecture ou écriture en base.
func TestUpdateAppSettingsRejectsInvalidEmailDomains(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &SettingsHandler{} // pas de base

	r := gin.New()
	r.PUT("/settings", h.UpdateAppSettings)
	body := `{"app_name":"A","app_icon":"i","dashboard_title":"D","welcome_message":"W","allowed_email_domains":"pas un domaine"}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings", strings.NewReader(body)))

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Domaines e-mail autorisés") {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}
