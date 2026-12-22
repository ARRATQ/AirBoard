package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"airboard/apierror"
	"airboard/models"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	codeTTL    = 5 * time.Minute
	accessTTL  = time.Hour
	refreshTTL = 30 * 24 * time.Hour // prolongé à chaque renouvellement
	// refreshReuseGrace : un client qui renvoie l'ancien jeton juste après un renouvellement
	// (requêtes simultanées, réponse perdue) est refusé sans perdre sa connexion. Au-delà,
	// l'ancien jeton a pu être volé : la connexion est supprimée.
	refreshReuseGrace = time.Minute
	// unusedClientTTL : application enregistrée mais jamais autorisée
	unusedClientTTL  = 24 * time.Hour
	lastUsedInterval = time.Minute
	maxRedirectURIs  = 10
	maxClientName    = 100
)

// newSecret renvoie un secret aléatoire et l'empreinte à conserver.
func newSecret() (secret, hash string) {
	b := make([]byte, 32)
	rand.Read(b) // ne renvoie jamais d'erreur (Go 1.24+)
	secret = base64.RawURLEncoding.EncodeToString(b)
	return secret, hashSecret(secret)
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// --- Découverte -------------------------------------------------------------------------

func (s *Server) protectedResourceMetadata(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"resource":                 s.resource(),
		"resource_name":            "AirBoard",
		"authorization_servers":    []string{s.baseURL},
		"scopes_supported":         []string{scope},
		"bearer_methods_supported": []string{"header"},
	})
}

func (s *Server) authorizationServerMetadata(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                         s.baseURL,
		"authorization_endpoint":                         s.baseURL + consentPath,
		"token_endpoint":                                 s.baseURL + oauthPrefix + "/token",
		"registration_endpoint":                          s.baseURL + oauthPrefix + "/register",
		"scopes_supported":                               []string{scope},
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"authorization_response_iss_parameter_supported": true,
	})
}

// --- Enregistrement des applications (RFC 7591) -----------------------------------------

func oauthError(c *gin.Context, status int, code, description string) {
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(status, gin.H{"error": code, "error_description": description})
}

func (s *Server) serverError(c *gin.Context, err error) {
	log.Printf("[MCP] %s %s : %v", c.Request.Method, c.Request.URL.Path, err)
	oauthError(c, http.StatusInternalServerError, "server_error", "internal error")
}

func (s *Server) registerClient(c *gin.Context) {
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		oauthError(c, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > maxRedirectURIs {
		oauthError(c, http.StatusBadRequest, "invalid_redirect_uri", fmt.Sprintf("1 to %d redirect_uris required", maxRedirectURIs))
		return
	}
	for _, uri := range req.RedirectURIs {
		if err := checkRedirectURI(uri); err != nil {
			oauthError(c, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
			return
		}
	}

	db := s.db.WithContext(c.Request.Context())
	if err := db.Where("created_at < ?", time.Now().Add(-unusedClientTTL)).
		Where("NOT EXISTS (SELECT 1 FROM mcp_connections mc WHERE mc.client_id = mcp_clients.id)").
		Delete(&models.MCPClient{}).Error; err != nil {
		s.serverError(c, err)
		return
	}

	id, _ := newSecret()
	client := models.MCPClient{ID: id, Name: cleanClientName(req.ClientName), RedirectURIs: req.RedirectURIs}
	if err := db.Create(&client).Error; err != nil {
		s.serverError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{
		"client_id":                  client.ID,
		"client_id_issued_at":        client.CreatedAt.Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      scope,
	})
}

// cleanClientName : le nom est choisi par l'application et affiché à la personne ; on retire
// les caractères de contrôle et de mise en forme (inversion du sens du texte, par exemple).
func cleanClientName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, name))
	if runes := []rune(name); len(runes) > maxClientName {
		name = string(runes[:maxClientName])
	}
	if name == "" {
		return "MCP client"
	}
	return name
}

// browserSchemes : schémas que le navigateur exécute ou affiche lui-même. Y renvoyer la
// personne après son accord lancerait du code dans la page d'AirBoard.
var browserSchemes = map[string]bool{
	"javascript": true, "data": true, "vbscript": true, "blob": true, "file": true,
	"filesystem": true, "about": true, "view-source": true, "ws": true, "wss": true, "ftp": true,
}

// checkRedirectURI accepte https, http vers la machine locale (applications de bureau) et les
// schémas privés d'applications (« cursor://… »).
func checkRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2000 {
		return errors.New("malformed redirect_uri")
	}
	switch {
	case u.Scheme == "" || u.Host == "" || u.Fragment != "" || u.User != nil:
		return errors.New("redirect_uri must be an absolute URI without fragment or credentials")
	case u.Scheme == "http" && !isLoopback(u):
		return errors.New("redirect_uri must use https")
	case browserSchemes[u.Scheme]:
		return errors.New("redirect_uri scheme not allowed")
	}
	return nil
}

func isLoopback(u *url.URL) bool {
	if u.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

// redirectAllowed compare à l'identique, sauf le port d'une adresse locale : une application
// de bureau en ouvre un différent à chaque connexion (RFC 8252, 7.3).
func redirectAllowed(registered []string, requested string) bool {
	req, err := url.Parse(requested)
	if err != nil {
		return false
	}
	for _, raw := range registered {
		if raw == requested {
			return true
		}
		reg, err := url.Parse(raw)
		if err != nil || req.Scheme != "http" || reg.Scheme != "http" || !isLoopback(req) || !isLoopback(reg) {
			continue
		}
		if reg.Hostname() == req.Hostname() && reg.Path == req.Path && reg.RawQuery == req.RawQuery &&
			req.User == nil && req.Fragment == "" {
			return true
		}
	}
	return false
}

// --- Accord de la personne --------------------------------------------------------------

type authorizationRequest struct {
	ClientID            string `form:"client_id" json:"client_id"`
	RedirectURI         string `form:"redirect_uri" json:"redirect_uri"`
	ResponseType        string `form:"response_type" json:"response_type"`
	CodeChallenge       string `form:"code_challenge" json:"code_challenge"`
	CodeChallengeMethod string `form:"code_challenge_method" json:"code_challenge_method"`
	State               string `form:"state" json:"state"`
	Resource            string `form:"resource" json:"resource"`
	Approve             bool   `form:"-" json:"approve"`
}

// checkAuthorization valide la demande de l'application. Une demande invalide est affichée à
// la personne et jamais renvoyée vers redirect_uri.
func (s *Server) checkAuthorization(c *gin.Context, req authorizationRequest) (models.MCPClient, bool) {
	var client models.MCPClient
	err := s.db.WithContext(c.Request.Context()).Where("id = ?", req.ClientID).First(&client).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		apierror.Respond(c, http.StatusBadRequest, "Application inconnue : supprimez puis ajoutez à nouveau AirBoard dans votre assistant")
		return client, false
	}
	if err != nil {
		log.Printf("[MCP] Lecture de l'application : %v", err)
		apierror.Respond(c, http.StatusInternalServerError, "Vérification de la demande impossible")
		return client, false
	}
	switch {
	case !redirectAllowed(client.RedirectURIs, req.RedirectURI):
		apierror.Respond(c, http.StatusBadRequest, "Adresse de retour non enregistrée par cette application")
	case req.ResponseType != "code":
		apierror.Respond(c, http.StatusBadRequest, "Demande invalide : response_type doit valoir « code »")
	case req.CodeChallengeMethod != "S256" || len(req.CodeChallenge) != 43:
		apierror.Respond(c, http.StatusBadRequest, "Demande invalide : PKCE S256 est obligatoire")
	case !s.isOwnResource(req.Resource):
		apierror.Respond(c, http.StatusBadRequest, "Demande invalide : elle vise un autre serveur que "+s.resource())
	default:
		return client, true
	}
	return client, false
}

// isOwnResource : le jeton demandé est bien destiné à ce serveur (RFC 8707). Le paramètre est
// facultatif pour les clients antérieurs à cette règle.
func (s *Server) isOwnResource(resource string) bool {
	resource = strings.TrimRight(resource, "/")
	return resource == "" || strings.EqualFold(resource, s.resource()) || strings.EqualFold(resource, s.baseURL)
}

// describeAuthorization renvoie à la page d'accord ce que la personne doit savoir.
func (s *Server) describeAuthorization(c *gin.Context) {
	var req authorizationRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		apierror.InvalidBody(c, err)
		return
	}
	client, ok := s.checkAuthorization(c, req)
	if !ok {
		return
	}
	who, err := s.loadCaller(c.Request.Context(), c.GetUint("user_id"))
	if err != nil {
		log.Printf("[MCP] %v", err)
		apierror.Respond(c, http.StatusInternalServerError, "Vérification du compte impossible")
		return
	}
	target, _ := url.Parse(req.RedirectURI) // validée ci-dessus
	c.JSON(http.StatusOK, gin.H{
		"client_name":   client.Name,
		"redirect_host": target.Scheme + "://" + target.Host,
		"local_app":     isLoopback(target),
		"can_connect":   who != nil,
	})
}

func (s *Server) decideAuthorization(c *gin.Context) {
	var req authorizationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.InvalidBody(c, err)
		return
	}
	client, ok := s.checkAuthorization(c, req)
	if !ok {
		return
	}
	if !req.Approve {
		c.JSON(http.StatusOK, gin.H{"redirect_to": s.redirectURL(req, url.Values{"error": {"access_denied"}})})
		return
	}

	ctx := c.Request.Context()
	userID := c.GetUint("user_id")
	who, err := s.loadCaller(ctx, userID)
	if err != nil {
		log.Printf("[MCP] %v", err)
		apierror.Respond(c, http.StatusInternalServerError, "Vérification du compte impossible")
		return
	}
	if who == nil {
		apierror.Respond(c, http.StatusForbidden, "Votre compte n'a aucun droit de publication à confier à un assistant")
		return
	}

	code, hash := newSecret()
	db := s.db.WithContext(ctx)
	err = db.Where("expires_at < ?", time.Now()).Delete(&models.MCPAuthCode{}).Error
	if err == nil {
		err = db.Create(&models.MCPAuthCode{
			CodeHash: hash, ClientID: client.ID, UserID: userID, RedirectURI: req.RedirectURI,
			CodeChallenge: req.CodeChallenge, ExpiresAt: time.Now().Add(codeTTL),
		}).Error
	}
	if err != nil {
		log.Printf("[MCP] Création du code : %v", err)
		apierror.Respond(c, http.StatusInternalServerError, "Autorisation impossible, réessayez")
		return
	}
	log.Printf("[MCP] Le compte %d autorise l'application %q (%s)", userID, client.Name, req.RedirectURI)
	c.JSON(http.StatusOK, gin.H{"redirect_to": s.redirectURL(req, url.Values{"code": {code}})})
}

// redirectURL ajoute la réponse, state et iss (RFC 9207) à l'adresse de retour.
func (s *Server) redirectURL(req authorizationRequest, answer url.Values) string {
	u, _ := url.Parse(req.RedirectURI) // validée par checkAuthorization
	q := u.Query()
	for k, v := range answer {
		q[k] = v
	}
	if req.State != "" {
		q.Set("state", req.State)
	}
	q.Set("iss", s.baseURL)
	u.RawQuery = q.Encode()
	return u.String()
}

// --- Jetons -----------------------------------------------------------------------------

var errInvalidGrant = errors.New("invalid grant")

func (s *Server) token(c *gin.Context) {
	if !s.isOwnResource(c.PostForm("resource")) {
		oauthError(c, http.StatusBadRequest, "invalid_target", "unknown resource")
		return
	}
	var access, refresh string
	var err error
	switch c.PostForm("grant_type") {
	case "authorization_code":
		access, refresh, err = s.exchangeCode(c)
	case "refresh_token":
		access, refresh, err = s.refresh(c)
	default:
		oauthError(c, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	if errors.Is(err, errInvalidGrant) {
		oauthError(c, http.StatusBadRequest, "invalid_grant", "invalid, expired or revoked grant")
		return
	}
	if err != nil {
		s.serverError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTTL.Seconds()),
		"refresh_token": refresh,
		"scope":         scope,
	})
}

func (s *Server) exchangeCode(c *gin.Context) (access, refresh string, err error) {
	ctx := c.Request.Context()
	// Usage unique : le code disparaît à la première présentation, valable ou non
	var codes []models.MCPAuthCode
	if err := s.db.WithContext(ctx).Clauses(clause.Returning{}).
		Where("code_hash = ?", hashSecret(c.PostForm("code"))).Delete(&codes).Error; err != nil {
		return "", "", err
	}
	if len(codes) != 1 {
		return "", "", errInvalidGrant
	}
	code := codes[0]
	redirect := c.PostForm("redirect_uri")
	if time.Now().After(code.ExpiresAt) || code.ClientID != c.PostForm("client_id") ||
		(redirect != "" && redirect != code.RedirectURI) ||
		!verifierMatches(c.PostForm("code_verifier"), code.CodeChallenge) {
		return "", "", errInvalidGrant
	}
	who, err := s.loadCaller(ctx, code.UserID)
	if err != nil {
		return "", "", err
	}
	if who == nil {
		return "", "", errInvalidGrant
	}

	now := time.Now()
	conn := models.MCPConnection{ClientID: code.ClientID, UserID: code.UserID, RefreshedAt: now,
		AccessExpiresAt: now.Add(accessTTL), RefreshExpiresAt: now.Add(refreshTTL)}
	access, conn.AccessHash = newSecret()
	refresh, conn.RefreshHash = newSecret()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("refresh_expires_at < ?", now).Delete(&models.MCPConnection{}).Error; err != nil {
			return err
		}
		return tx.Create(&conn).Error
	})
	return access, refresh, err
}

func verifierMatches(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func (s *Server) refresh(c *gin.Context) (access, refresh string, err error) {
	ctx := c.Request.Context()
	hash, clientID, now := hashSecret(c.PostForm("refresh_token")), c.PostForm("client_id"), time.Now()

	var conn models.MCPConnection
	err = s.db.WithContext(ctx).Where("client_id = ?", clientID).
		Where("refresh_hash = ? OR previous_refresh_hash = ?", hash, hash).First(&conn).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", errInvalidGrant
	}
	if err != nil {
		return "", "", err
	}
	if conn.RefreshHash != hash {
		if now.Sub(conn.RefreshedAt) > refreshReuseGrace {
			log.Printf("[MCP] Ancien jeton réutilisé : connexion %d supprimée", conn.ID)
			if err := s.db.WithContext(ctx).Delete(&conn).Error; err != nil {
				return "", "", err
			}
		}
		return "", "", errInvalidGrant
	}
	if now.After(conn.RefreshExpiresAt) {
		return "", "", errInvalidGrant
	}
	who, err := s.loadCaller(ctx, conn.UserID)
	if err != nil {
		return "", "", err
	}
	if who == nil {
		return "", "", errInvalidGrant
	}

	access, accessHash := newSecret()
	refresh, refreshHash := newSecret()
	// La condition sur refresh_hash garantit un seul gagnant entre renouvellements simultanés
	res := s.db.WithContext(ctx).Model(&models.MCPConnection{}).
		Where("id = ? AND refresh_hash = ?", conn.ID, hash).
		Updates(map[string]any{
			"access_hash": accessHash, "access_expires_at": now.Add(accessTTL),
			"refresh_hash": refreshHash, "refresh_expires_at": now.Add(refreshTTL),
			"previous_refresh_hash": hash, "refreshed_at": now,
		})
	if res.Error != nil {
		return "", "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", "", errInvalidGrant
	}
	return access, refresh, nil
}

// verifyAccessToken contrôle le jeton de chaque requête MCP, puis relit le compte : retirer un
// droit, désactiver le compte ou exclure son domaine e-mail agit aussi sur l'assistant.
func (s *Server) verifyAccessToken(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	var conn models.MCPConnection
	err := s.db.WithContext(ctx).Preload("Client").Where("access_hash = ?", hashSecret(token)).First(&conn).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		log.Printf("[MCP] Lecture du jeton : %v", err)
		return nil, errors.New("internal error")
	}
	now := time.Now()
	if now.After(conn.AccessExpiresAt) {
		return nil, auth.ErrInvalidToken
	}
	who, err := s.loadCaller(ctx, conn.UserID)
	if err != nil {
		log.Printf("[MCP] %v", err)
		return nil, errors.New("internal error")
	}
	if who == nil {
		return nil, auth.ErrInvalidToken
	}
	who.client = conn.Client.Name
	if conn.LastUsedAt == nil || now.Sub(*conn.LastUsedAt) > lastUsedInterval {
		if err := s.db.WithContext(ctx).Model(&conn).UpdateColumn("last_used_at", now).Error; err != nil {
			log.Printf("[MCP] Date d'utilisation : %v", err)
		}
	}
	return &auth.TokenInfo{
		Scopes:     []string{scope},
		Expiration: conn.AccessExpiresAt,
		UserID:     fmt.Sprint(conn.UserID),
		Extra:      map[string]any{callerKey: who},
	}, nil
}

// --- Administration ---------------------------------------------------------------------

type connectionView struct {
	models.MCPConnection
	ClientName string `json:"client_name"`
	Username   string `json:"username"`
	Email      string `json:"email"`
}

// adminOverview : adresse à donner à l'assistant et connexions en cours.
func (s *Server) adminOverview(c *gin.Context) {
	var conns []models.MCPConnection
	if err := s.db.WithContext(c.Request.Context()).Preload("Client").Preload("User").
		Where("refresh_expires_at > ?", time.Now()).Order("created_at DESC").Find(&conns).Error; err != nil {
		log.Printf("[MCP] Liste des connexions : %v", err)
		apierror.Respond(c, http.StatusInternalServerError, "Lecture des connexions impossible")
		return
	}
	views := make([]connectionView, len(conns))
	for i, conn := range conns {
		views[i] = connectionView{MCPConnection: conn, ClientName: conn.Client.Name, Username: conn.User.Username, Email: conn.User.Email}
	}
	c.JSON(http.StatusOK, gin.H{"url": s.resource(), "connections": views})
}

func (s *Server) revokeConnection(c *gin.Context) {
	res := s.db.WithContext(c.Request.Context()).Where("id = ?", c.Param("id")).Delete(&models.MCPConnection{})
	if res.Error != nil {
		log.Printf("[MCP] Suppression de la connexion : %v", res.Error)
		apierror.Respond(c, http.StatusInternalServerError, "Suppression de la connexion impossible")
		return
	}
	if res.RowsAffected == 0 {
		apierror.Respond(c, http.StatusNotFound, "Connexion introuvable")
		return
	}
	log.Printf("[MCP] Connexion %s supprimée par l'utilisateur %d", c.Param("id"), c.GetUint("user_id"))
	c.JSON(http.StatusOK, gin.H{"message": "Connexion supprimée"})
}
