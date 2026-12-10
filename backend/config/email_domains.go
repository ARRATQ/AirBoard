package config

import "strings"

// parseEmailDomains lit une liste de domaines séparés par des virgules ou des espaces,
// en minuscules. « @exemple.ma » est accepté comme « exemple.ma ».
func parseEmailDomains(raw string) []string {
	var domains []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item), "@"))
		if d != "" {
			domains = append(domains, d)
		}
	}
	return domains
}

// EmailDomainRestricted indique si une liste de domaines autorisés est configurée.
func (s SecurityConfig) EmailDomainRestricted() bool {
	return len(s.AllowedEmailDomains) > 0
}

// EmailDomainAllowed indique si l'adresse appartient à un domaine autorisé.
// Sans liste configurée, toute adresse est acceptée. Une entrée « exemple.ma »
// n'accepte que ce domaine exact ; « *.exemple.ma » accepte aussi ses sous-domaines.
func (s SecurityConfig) EmailDomainAllowed(email string) bool {
	if !s.EmailDomainRestricted() {
		return true
	}
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	for _, allowed := range s.AllowedEmailDomains {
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
