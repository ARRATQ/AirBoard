package emaildomain

import (
	"context"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	got := Parse(" Exemple.MA, @partenaire.ma ;*.Exemple.org  partenaire.ma")
	want := []string{"exemple.ma", "partenaire.ma", "*.exemple.org"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse = %v, want %v", got, want)
	}
	if got := Parse(""); got != nil {
		t.Fatalf("empty input should give no domain, got %v", got)
	}
}

func TestNormalize(t *testing.T) {
	got, err := Normalize("Exemple.ma;  *.rh.exemple.ma\n@autre.org")
	if err != nil || got != "exemple.ma, *.rh.exemple.ma, autre.org" {
		t.Fatalf("Normalize = %q, %v", got, err)
	}
	if got, err := Normalize("  "); err != nil || got != "" {
		t.Fatalf("Normalize(blank) = %q, %v", got, err)
	}
	for _, bad := range []string{"exemple", "*.ma*", "ex ample.ma@x", "a..ma", "-a.ma", "*.", "http://a.ma"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%q) should fail", bad)
		}
	}
}

func TestMatch(t *testing.T) {
	if !Match(nil, "xx@example.com") {
		t.Fatal("without a list every address must be allowed")
	}
	domains := Parse("exemple.ma, *.exemple.org")
	cases := []struct {
		email string
		want  bool
	}{
		{"agent@exemple.ma", true},
		{"Agent@Exemple.MA ", true},
		{"xx@example.com", false},
		{"agent@sub.exemple.ma", false}, // domaine exact seulement
		{"agent@exemple.ma.evil.com", false},
		{"agent@evilexemple.ma", false},
		{"a@exemple.org", true},
		{"a@rh.exemple.org", true},
		{"a@notexemple.org", false},
		{"x@exemple.ma@example.com", false}, // le domaine est après le dernier @
		{"", false},
		{"pas-une-adresse", false},
		{"@exemple.ma", false},
		{"agent@", false},
	}
	for _, tc := range cases {
		if got := Match(domains, tc.email); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.email, got, tc.want)
		}
	}
}

func TestNilPolicyAllowsAll(t *testing.T) {
	var p *Policy
	if !p.Allowed(context.Background(), "xx@example.com") {
		t.Fatal("a nil policy must allow every address")
	}
	p.Invalidate() // ne panique pas
}
