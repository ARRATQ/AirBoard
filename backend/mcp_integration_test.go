//go:build integration

package main

// Parcours complet d'un assistant IA, avec le client MCP officiel : découverte, enregistrement,
// accord de la personne, outils, droits et coupure. Base Postgres DÉDIÉE (voir TestSeed) :
//
//	AIRBOARD_MIGRATION_TEST_DSN="…" go test -tags integration -run TestMCP -v .

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"airboard/config"
	"airboard/database"
	"airboard/middleware"
	"airboard/models"
	"airboard/services"
	"airboard/services/chat"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type mcpEnv struct {
	t   *testing.T
	db  *gorm.DB
	am  *middleware.AuthMiddleware
	url string
}

func newMCPEnv(t *testing.T) *mcpEnv {
	dsn := os.Getenv("AIRBOARD_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("AIRBOARD_MIGRATION_TEST_DSN non défini")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("connexion: %v", err)
	}
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.JWT = config.JWTConfig{Secret: strings.Repeat("s3cret", 10), TokenExpirationHours: 1, RefreshExpirationDays: 1}
	cfg.Storage.UploadDir = t.TempDir()

	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	cfg.Server.PublicURL = srv.URL + "/" // barre finale tolérée
	storage, err := services.NewLocalStorage(cfg.Storage.UploadDir, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	handler = newRouter(cfg, db, storage, services.NewGamificationService(db), chat.NewHub())

	e := &mcpEnv{t: t, db: db, am: middleware.NewAuthMiddleware(cfg, db), url: srv.URL}
	var settings models.AppSettings
	db.FirstOrCreate(&settings)
	e.enable(true)
	t.Cleanup(func() { e.enable(false) })
	return e
}

func (e *mcpEnv) enable(on bool) {
	if err := e.db.Exec("UPDATE app_settings SET mcp_enabled = ?, allowed_email_domains = ''", on).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *mcpEnv) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

// user crée un compte ; perms : {permission: portée}.
func (e *mcpEnv) user(role string, perms map[string]string, groups ...models.Group) models.User {
	e.t.Helper()
	name := fmt.Sprintf("mcp-%d", time.Now().UnixNano())
	u := models.User{Username: name, Email: name + "@example.test", Role: role, IsActive: true, Groups: groups}
	e.must(e.db.Create(&u).Error)
	if len(perms) > 0 {
		r := models.AccessRole{Name: name}
		for p, scope := range perms {
			r.Permissions = append(r.Permissions, models.AccessRolePermission{Permission: p, Scope: scope})
		}
		e.must(e.db.Create(&r).Error)
		e.must(e.db.Exec("INSERT INTO user_access_roles (user_id, access_role_id) VALUES (?, ?)", u.ID, r.ID).Error)
	}
	return u
}

// api appelle AirBoard avec la session de la personne (le navigateur).
func (e *mcpEnv) api(u models.User, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, e.url+path, bytes.NewReader(raw))
	token, err := e.am.GenerateToken(&u)
	e.must(err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	e.must(err)
	defer resp.Body.Close()
	out := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// connect fait tout le parcours comme un vrai assistant ; la personne accepte.
func (e *mcpEnv) connect(u models.User) (*mcp.ClientSession, error) {
	e.t.Helper()
	const callback = "http://localhost:7777/callback"
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "Assistant de test", RedirectURIs: []string{callback}, GrantTypes: []string{"authorization_code", "refresh_token"},
		}},
		AuthorizationCodeFetcher: func(_ context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			target, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			if target.Path != "/auth/mcp" {
				return nil, fmt.Errorf("page d'accord inattendue : %s", args.URL)
			}
			form := map[string]any{"approve": true}
			for k := range target.Query() {
				form[k] = target.Query().Get(k)
			}
			status, out := e.api(u, "POST", "/api/v1/mcp/oauth/authorize", form)
			if status != 200 {
				return nil, fmt.Errorf("accord refusé (%d) : %v", status, out)
			}
			back, err := url.Parse(out["redirect_to"].(string))
			if err != nil {
				return nil, err
			}
			q := back.Query()
			return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
		},
	})
	e.must(err)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: e.url + "/mcp", OAuthHandler: handler}, nil)
	if err == nil {
		e.t.Cleanup(func() { session.Close() })
	}
	return session, err
}

func (e *mcpEnv) mustConnect(u models.User) *mcp.ClientSession {
	e.t.Helper()
	s, err := e.connect(u)
	if err != nil {
		e.t.Fatalf("connexion : %v", err)
	}
	return s
}

// call renvoie le résultat, ou le message d'erreur de l'outil.
func (e *mcpEnv) call(s *mcp.ClientSession, tool string, args map[string]any) (map[string]any, string) {
	e.t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return nil, err.Error()
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		return nil, text
	}
	out := map[string]any{}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		e.t.Fatalf("%s : %s", tool, text)
	}
	return out, ""
}

func (e *mcpEnv) ok(s *mcp.ClientSession, tool string, args map[string]any) map[string]any {
	e.t.Helper()
	out, msg := e.call(s, tool, args)
	if msg != "" {
		e.t.Fatalf("%s : %s", tool, msg)
	}
	return out
}

func tools(t *testing.T, s *mcp.ClientSession) string {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return strings.Join(names, " ")
}

func TestMCPAdminPublishesEverything(t *testing.T) {
	e := newMCPEnv(t)
	admin := e.user("admin", nil)
	s := e.mustConnect(admin)

	if o := e.ok(s, "get_publishing_options", nil); o["can_manage_announcements"] != true {
		t.Errorf("options : %v", o)
	}

	n := e.ok(s, "create_news", map[string]any{"title": "Actualité & événement MCP", "content": "## Bonjour\n\nTexte **gras**.", "publish": false})
	if n["published"] != false {
		t.Errorf("brouillon publié : %v", n)
	}
	slug := n["slug"].(string)
	var stored models.News
	e.must(e.db.Where("slug = ?", slug).First(&stored).Error)
	if stored.AuthorID != admin.ID || !strings.HasPrefix(stored.Content, `{"type":"doc"`) {
		t.Errorf("article enregistré : auteur %d, contenu %s", stored.AuthorID, stored.Content)
	}
	e.must(e.db.Model(&stored).UpdateColumn("is_pinned", true).Error)
	e.ok(s, "update_news", map[string]any{"slug": slug, "publish": true})
	got := e.ok(s, "get_news", map[string]any{"slug": slug})
	if got["published"] != true || got["title"] != "Actualité & événement MCP" || got["content"] != "## Bonjour\n\nTexte **gras**." {
		t.Errorf("après publication : %v", got)
	}
	e.must(e.db.First(&stored, stored.ID).Error)
	if !stored.IsPinned {
		t.Error("l'épinglage est perdu à la modification")
	}
	if l := e.ok(s, "list_news", map[string]any{"status": "published", "search": "Actualité & événement MCP", "page_size": 5}); l["total"].(float64) < 1 {
		t.Errorf("liste : %v", l)
	}

	ev := e.ok(s, "create_event", map[string]any{"title": "Réunion MCP", "start_date": "2027-07-05T10:00", "end_date": "2027-07-05T11:00",
		"timezone": "Europe/Paris", "publish": true, "location": "Salle 1", "description": "Ordre du *jour*"})
	if ev["start_date"] != "2027-07-05T10:00:00+02:00" {
		t.Errorf("heure de début : %v", ev["start_date"])
	}
	e.ok(s, "update_event", map[string]any{"slug": ev["slug"], "status": "cancelled"})
	ev = e.ok(s, "get_event", map[string]any{"slug": ev["slug"]})
	if ev["status"] != "cancelled" || ev["location"] != "Salle 1" || ev["end_date"] != "2027-07-05T11:00:00+02:00" || ev["description"] != "Ordre du *jour*" {
		t.Errorf("événement modifié : %v", ev)
	}
	if _, msg := e.call(s, "create_event", map[string]any{"title": "x", "start_date": "2027-07-05T10:00", "end_date": "2027-07-04T10:00", "timezone": "UTC", "publish": false}); !strings.Contains(msg, "date de fin") {
		t.Errorf("fin avant début : %q", msg)
	}

	p := e.ok(s, "create_poll", map[string]any{"question": "Oui ?", "options": []string{"oui", "non"}, "open": true})
	e.ok(s, "get_poll_results", map[string]any{"id": p["id"]})
	e.ok(s, "close_poll", map[string]any{"id": p["id"]})
	if l := e.ok(s, "list_polls", map[string]any{"status": "closed"}); l["total"].(float64) < 1 {
		t.Errorf("sondages : %v", l)
	}

	a := e.ok(s, "create_announcement", map[string]any{"title": "Info", "content": "x", "active": false, "end_date": "2027-01-01", "timezone": "UTC"})
	a = e.ok(s, "update_announcement", map[string]any{"id": a["id"], "active": true})
	if a["is_active"] != true || a["end_date"] == nil || a["content"] != "x" {
		t.Errorf("annonce : %v", a)
	}
	e.ok(s, "list_announcements", nil)
}

func TestMCPFollowsAccountPermissions(t *testing.T) {
	e := newMCPEnv(t)
	tag := fmt.Sprint(time.Now().UnixNano())
	mine, other := models.Group{Name: "mcp-a" + tag, IsActive: true}, models.Group{Name: "mcp-b" + tag, IsActive: true}
	e.must(e.db.Create(&mine).Error)
	e.must(e.db.Create(&other).Error)

	if _, err := e.connect(e.user("user", nil)); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("un compte sans droit de publication a pu se connecter : %v", err)
	}

	editor := e.user("user", map[string]string{models.PermNewsManage: models.ScopeGroups}, mine)
	s := e.mustConnect(editor)
	if got := tools(t, s); got != "create_news get_news get_publishing_options list_news update_news" {
		t.Errorf("outils proposés : %s", got)
	}
	news := func(groups ...uint) map[string]any {
		return map[string]any{"title": "Groupe", "content": "x", "publish": true, "target_group_ids": groups}
	}
	if _, msg := e.call(s, "create_news", news()); !strings.Contains(msg, "groupe cible") {
		t.Errorf("article pour tous accepté : %q", msg)
	}
	if _, msg := e.call(s, "create_news", news(other.ID)); !strings.Contains(msg, "groupes couverts") {
		t.Errorf("article pour un autre groupe accepté : %q", msg)
	}
	e.ok(s, "create_news", news(mine.ID))
	if o := fmt.Sprint(e.ok(s, "get_publishing_options", nil)["can_publish"]); !strings.Contains(o, mine.Name) || strings.Contains(o, other.Name) {
		t.Errorf("groupes proposés : %s", o)
	}
	if _, msg := e.call(s, "create_announcement", map[string]any{"title": "x", "active": true}); msg == "" {
		t.Error("annonce créée sans être admin")
	}
}

// rawToken obtient des jetons sans client MCP, pour tester les cas limites.
func (e *mcpEnv) rawToken(u models.User) (clientID string, tokens map[string]any) {
	e.t.Helper()
	_, reg := e.api(u, "POST", "/api/v1/mcp/oauth/register", map[string]any{"client_name": "brut", "redirect_uris": []string{"https://client.example/cb"}})
	clientID = reg["client_id"].(string)
	// vecteur de test de la RFC 7636
	req := map[string]any{"client_id": clientID, "redirect_uri": "https://client.example/cb", "response_type": "code",
		"code_challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "code_challenge_method": "S256", "state": "st", "approve": true}
	_, out := e.api(u, "POST", "/api/v1/mcp/oauth/authorize", req)
	back, _ := url.Parse(out["redirect_to"].(string))
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {back.Query().Get("code")},
		"redirect_uri": {"https://client.example/cb"}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"}}
	status, tokens := e.post("/token", form)
	if status != 200 {
		e.t.Fatalf("échange du code : %d %v", status, tokens)
	}
	if status, _ := e.post("/token", form); status != 400 {
		e.t.Errorf("code réutilisé : %d", status)
	}
	return clientID, tokens
}

func (e *mcpEnv) post(path string, form url.Values) (int, map[string]any) {
	e.t.Helper()
	resp, err := http.PostForm(e.url+"/api/v1/mcp/oauth"+path, form)
	e.must(err)
	defer resp.Body.Close()
	out := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *mcpEnv) ping(token any) (int, http.Header) {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.url+"/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != nil {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %v", token))
	}
	resp, err := http.DefaultClient.Do(req)
	e.must(err)
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header
}

func (e *mcpEnv) expect(token any, want int, when string) {
	e.t.Helper()
	if got, _ := e.ping(token); got != want {
		e.t.Errorf("%s : %d, %d attendu", when, got, want)
	}
}

func TestMCPTokens(t *testing.T) {
	e := newMCPEnv(t)
	admin := e.user("admin", nil)

	status, header := e.ping(nil)
	if want := `resource_metadata="` + e.url + `/.well-known/oauth-protected-resource/mcp"`; status != 401 || !strings.Contains(header.Get("WWW-Authenticate"), want) {
		t.Errorf("sans jeton : %d %s", status, header.Get("WWW-Authenticate"))
	}
	session, _ := e.am.GenerateToken(&admin)
	e.expect(session, 401, "jeton de session AirBoard présenté au serveur MCP")

	clientID, first := e.rawToken(admin)
	e.expect(first["access_token"], 200, "jeton valable")
	if status, _ := e.api(admin, "GET", "/api/v1/home", nil); status != 200 {
		t.Errorf("session : %d", status)
	}
	req, _ := http.NewRequest("GET", e.url+"/api/v1/home", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %v", first["access_token"]))
	resp, err := http.DefaultClient.Do(req)
	e.must(err)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("jeton MCP accepté par l'API : %d", resp.StatusCode)
	}

	refresh := func(token any) (int, map[string]any) {
		return e.post("/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {fmt.Sprint(token)}})
	}
	status, second := refresh(first["refresh_token"])
	if status != 200 {
		t.Fatalf("renouvellement : %d %v", status, second)
	}
	e.expect(first["access_token"], 401, "ancien jeton d'accès")
	e.expect(second["access_token"], 200, "nouveau jeton d'accès")
	if status, out := refresh(first["refresh_token"]); status != 400 || out["error"] != "invalid_grant" {
		t.Errorf("ancien jeton de renouvellement : %d %v", status, out)
	}
	e.expect(second["access_token"], 200, "réutilisation immédiate tolérée")
	e.must(e.db.Exec("UPDATE mcp_connections SET refreshed_at = now() - interval '5 minutes' WHERE client_id = ?", clientID).Error)
	refresh(first["refresh_token"])
	e.expect(second["access_token"], 401, "réutilisation tardive : connexion supprimée")
}

func TestMCPStopsWithAccountOrSetting(t *testing.T) {
	e := newMCPEnv(t)
	admin := e.user("admin", nil)
	victim := e.user("admin", nil)
	_, tokens := e.rawToken(victim)
	token := tokens["access_token"]
	e.expect(token, 200, "au départ")

	e.enable(false)
	e.expect(token, 404, "réglage coupé")
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server"} {
		resp, err := http.Get(e.url + path)
		e.must(err)
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Errorf("%s : %d", path, resp.StatusCode)
		}
	}
	e.enable(true)
	e.expect(token, 200, "réglage rétabli")

	// Domaine e-mail exclu par l'admin : l'assistant est coupé comme les sessions
	body := map[string]any{"app_name": "A", "app_icon": "i", "dashboard_title": "d", "welcome_message": "w", "allowed_email_domains": "autre.test"}
	e.must(e.db.Model(&admin).Update("email", admin.Username+"@autre.test").Error)
	if status, out := e.api(admin, "PUT", "/api/v1/admin/settings", body); status != 200 {
		t.Fatalf("réglages : %d %v", status, out)
	}
	e.expect(token, 401, "domaine e-mail exclu")
	body["allowed_email_domains"] = ""
	_, out := e.api(admin, "PUT", "/api/v1/admin/settings", body)
	if out["data"].(map[string]any)["mcp_enabled"] != true {
		t.Error("enregistrer les paramètres sans mcp_enabled a coupé la connexion")
	}
	e.expect(token, 200, "domaine rétabli")

	// L'admin supprime la connexion
	_, overview := e.api(admin, "GET", "/api/v1/admin/mcp", nil)
	if overview["url"] != e.url+"/mcp" {
		t.Errorf("adresse affichée : %v", overview["url"])
	}
	for _, raw := range overview["connections"].([]any) {
		if conn := raw.(map[string]any); conn["username"] == victim.Username {
			e.api(admin, "DELETE", fmt.Sprintf("/api/v1/admin/mcp/connections/%v", conn["id"]), nil)
		}
	}
	e.expect(token, 401, "connexion supprimée")
}

func TestMCPRejectsBadAuthorizationRequests(t *testing.T) {
	e := newMCPEnv(t)
	admin := e.user("admin", nil)
	_, reg := e.api(admin, "POST", "/api/v1/mcp/oauth/register", map[string]any{"redirect_uris": []string{"https://client.example/cb"}})
	valid := map[string]any{"client_id": reg["client_id"], "redirect_uri": "https://client.example/cb", "response_type": "code",
		"code_challenge": strings.Repeat("a", 43), "code_challenge_method": "S256", "resource": e.url + "/mcp", "approve": true}
	for field, bad := range map[string]any{
		"client_id": "inconnu", "redirect_uri": "https://evil.example/cb", "response_type": "token",
		"code_challenge": "", "code_challenge_method": "plain", "resource": "https://other.example/mcp",
	} {
		req := map[string]any{}
		for k, v := range valid {
			req[k] = v
		}
		req[field] = bad
		if status, out := e.api(admin, "POST", "/api/v1/mcp/oauth/authorize", req); status != 400 {
			t.Errorf("%s = %v : %d %v", field, bad, status, out)
		}
	}
	valid["approve"] = false
	_, out := e.api(admin, "POST", "/api/v1/mcp/oauth/authorize", valid)
	if to := fmt.Sprint(out["redirect_to"]); !strings.Contains(to, "error=access_denied") || strings.Contains(to, "code=") {
		t.Errorf("refus de la personne : %s", to)
	}
}
