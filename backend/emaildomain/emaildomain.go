// Package emaildomain applique la liste des domaines e-mail autorisés à se connecter et
// à créer un compte, réglée par l'admin (app_settings.allowed_email_domains).
package emaildomain

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"airboard/models"

	"gorm.io/gorm"
)

// cacheTTL borne le délai avant qu'un changement fait sur une autre instance s'applique.
const cacheTTL = 30 * time.Second

var domainPattern = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// Parse lit une liste de domaines séparés par des virgules, points-virgules ou espaces,
// en minuscules. « @exemple.ma » est lu comme « exemple.ma ». Les doublons sont retirés.
func Parse(raw string) []string {
	var domains []string
	seen := map[string]bool{}
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item), "@"))
		if d != "" && !seen[d] {
			seen[d] = true
			domains = append(domains, d)
		}
	}
	return domains
}

// Normalize valide une saisie et renvoie la forme enregistrée (« a.ma, *.b.ma »).
func Normalize(raw string) (string, error) {
	domains := Parse(raw)
	for _, d := range domains {
		if !domainPattern.MatchString(d) {
			return "", fmt.Errorf("domaine invalide : %q", d)
		}
	}
	return strings.Join(domains, ", "), nil
}

// Match indique si l'adresse appartient à un des domaines. Sans domaine, toute adresse
// est acceptée. « exemple.ma » n'accepte que ce domaine exact ; « *.exemple.ma » accepte
// aussi ses sous-domaines.
func Match(domains []string, email string) bool {
	if len(domains) == 0 {
		return true
	}
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	for _, allowed := range domains {
		if parent, ok := strings.CutPrefix(allowed, "*."); ok {
			if domain == parent || strings.HasSuffix(domain, "."+parent) {
				return true
			}
			continue
		}
		if domain == allowed {
			return true
		}
	}
	return false
}

// Policy lit la liste en base, avec un cache court. Une Policy nil accepte toute adresse.
type Policy struct {
	db       *gorm.DB
	mu       sync.Mutex
	domains  []string
	loaded   bool
	loadedAt time.Time
	static   bool // liste fixe, jamais relue (tests)
	now      func() time.Time
}

// Fixed crée une politique à liste fixe, sans base (tests).
func Fixed(domains ...string) *Policy {
	return &Policy{domains: Parse(strings.Join(domains, ",")), loaded: true, static: true, now: time.Now}
}

// NewPolicy crée une politique adossée aux paramètres de l'application.
func NewPolicy(db *gorm.DB) *Policy {
	return &Policy{db: db, now: time.Now}
}

// Invalidate force la relecture en base (après un changement des paramètres).
func (p *Policy) Invalidate() {
	if p == nil || p.static {
		return
	}
	p.mu.Lock()
	p.loaded = false
	p.mu.Unlock()
}

// Domains renvoie la liste en vigueur (vide : aucun filtre).
func (p *Policy) Domains(ctx context.Context) ([]string, error) {
	if p == nil {
		return nil, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.static || p.db == nil {
		return p.domains, nil
	}
	if p.loaded && p.now().Sub(p.loadedAt) < cacheTTL {
		return p.domains, nil
	}
	var settings models.AppSettings
	err := p.db.WithContext(ctx).Select("id", "allowed_email_domains").Order("id").Limit(1).Find(&settings).Error
	if err != nil {
		if p.loaded {
			// Base momentanément indisponible : garder la dernière liste connue
			log.Printf("[EmailDomains] Relecture impossible, liste précédente conservée : %v", err)
			return p.domains, nil
		}
		return nil, fmt.Errorf("lecture des domaines autorisés : %w", err)
	}
	p.domains = Parse(settings.AllowedEmailDomains)
	p.loaded = true
	p.loadedAt = p.now()
	return p.domains, nil
}

// Allowed indique si l'adresse peut se connecter. Si la liste est illisible, l'adresse
// est refusée : mieux vaut un refus temporaire qu'une ouverture à tous.
func (p *Policy) Allowed(ctx context.Context, email string) bool {
	domains, err := p.Domains(ctx)
	if err != nil {
		log.Printf("[EmailDomains] %v : connexion de %s refusée", err, email)
		return false
	}
	return Match(domains, email)
}
