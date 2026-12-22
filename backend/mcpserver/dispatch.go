package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"airboard/models"
)

// memoryResponse reçoit la réponse d'un appel interne à l'API.
type memoryResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *memoryResponse) Header() http.Header { return r.header }
func (r *memoryResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}
func (r *memoryResponse) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

// call appelle une route de l'API (/api/v1…) avec le compte de la personne, sans passer par le
// réseau. Un refus de l'API devient une erreur lisible par l'assistant.
func (w *caller) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	// path est déjà échappé par l'appelant (les slugs peuvent contenir des accents)
	target := "/api/v1" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	// Jeton de session interne : il ne quitte pas le processus
	token, err := w.srv.auth.GenerateToken(&w.user)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "airboard-mcp")
	req.RemoteAddr = "127.0.0.1:0"

	resp := &memoryResponse{header: http.Header{}}
	w.srv.api.ServeHTTP(resp, req)

	if resp.status >= 400 {
		var apiErr models.ErrorResponse
		if json.Unmarshal(resp.body.Bytes(), &apiErr) == nil && apiErr.Error != "" {
			return errors.New(apiErr.Error)
		}
		return fmt.Errorf("AirBoard a répondu %d", resp.status)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(resp.body.Bytes(), out)
}

// managePrefix choisit la route de gestion selon la portée de la permission, comme l'interface :
// /editor pour tout le site, /group-admin pour les groupes de la personne.
func (w *caller) managePrefix(permission string) string {
	if w.access.Scope(permission) == models.ScopeAll {
		return "/editor"
	}
	return "/group-admin"
}
