package handlers

import (
	"context"
	"errors"
	"testing"

	"airboard/config"
	"airboard/emaildomain"
	"airboard/middleware"
)

func TestFindOrCreateOAuthUserRefusesEmail(t *testing.T) {
	// Pas de base : le refus doit venir avant toute lecture ou création de compte.
	am := middleware.NewAuthMiddleware(&config.Config{}, nil)
	am.SetEmailDomains(emaildomain.Fixed("exemple.ma"))
	h := &OAuthHandler{authMiddleware: am}

	cases := []struct {
		name     string
		provider string
		info     map[string]interface{}
	}{
		{"google, other domain", "google", map[string]interface{}{"email": "xx@example.com", "sub": "1", "email_verified": true}},
		{"google, allowed domain but unverified", "google", map[string]interface{}{"email": "a@exemple.ma", "sub": "1", "email_verified": false}},
		{"google v2, unverified", "google", map[string]interface{}{"email": "a@exemple.ma", "sub": "1", "verified_email": false}},
		{"microsoft, other domain", "microsoft", map[string]interface{}{"mail": "xx@example.com", "id": "1"}},
		{"microsoft, guest UPN", "microsoft", map[string]interface{}{"userPrincipalName": "xx_example.com#EXT#@tenant.onmicrosoft.com", "id": "1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.findOrCreateOAuthUser(context.Background(), tc.provider, tc.info)
			if !errors.Is(err, errOAuthEmailRefused) {
				t.Fatalf("err = %v, want errOAuthEmailRefused", err)
			}
		})
	}
}

func TestEmailMarkedUnverified(t *testing.T) {
	for _, tc := range []struct {
		info map[string]interface{}
		want bool
	}{
		{map[string]interface{}{}, false},
		{map[string]interface{}{"email_verified": true}, false},
		{map[string]interface{}{"email_verified": false}, true},
		{map[string]interface{}{"email_verified": "false"}, true},
		{map[string]interface{}{"verified_email": false}, true},
	} {
		if got := emailMarkedUnverified(tc.info); got != tc.want {
			t.Errorf("emailMarkedUnverified(%v) = %v, want %v", tc.info, got, tc.want)
		}
	}
}
