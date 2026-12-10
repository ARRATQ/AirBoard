package config

import (
	"reflect"
	"testing"
)

func TestParseEmailDomains(t *testing.T) {
	got := parseEmailDomains(" MarocPME.gov.ma, @partenaire.ma ;*.Exemple.org  ")
	want := []string{"marocpme.gov.ma", "partenaire.ma", "*.exemple.org"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseEmailDomains = %v, want %v", got, want)
	}
	if got := parseEmailDomains(""); got != nil {
		t.Fatalf("empty input should give no domain, got %v", got)
	}
}

func TestEmailDomainAllowed(t *testing.T) {
	open := SecurityConfig{}
	if !open.EmailDomainAllowed("xx@example.com") {
		t.Fatal("without a list every address must be allowed")
	}

	s := SecurityConfig{AllowedEmailDomains: parseEmailDomains("marocpme.gov.ma, *.exemple.org")}
	cases := []struct {
		email string
		want  bool
	}{
		{"agent@marocpme.gov.ma", true},
		{"Agent@MarocPME.gov.ma ", true},
		{"xx@example.com", false},
		{"agent@sub.marocpme.gov.ma", false}, // domaine exact seulement
		{"agent@marocpme.gov.ma.evil.com", false},
		{"agent@evilmarocpme.gov.ma", false},
		{"a@exemple.org", true},
		{"a@rh.exemple.org", true},
		{"a@notexemple.org", false},
		{"x@marocpme.gov.ma@example.com", false}, // le domaine est après le dernier @
		{"", false},
		{"pas-une-adresse", false},
		{"@marocpme.gov.ma", false},
		{"agent@", false},
	}
	for _, tc := range cases {
		if got := s.EmailDomainAllowed(tc.email); got != tc.want {
			t.Errorf("EmailDomainAllowed(%q) = %v, want %v", tc.email, got, tc.want)
		}
	}
}
