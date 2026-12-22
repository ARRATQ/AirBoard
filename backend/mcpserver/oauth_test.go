package mcpserver

import "testing"

func TestCheckRedirectURI(t *testing.T) {
	for uri, ok := range map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":  true,
		"http://localhost:3118/callback":           true,
		"http://127.0.0.1/callback":                true,
		"http://[::1]:9/cb":                        true,
		"cursor://anysphere.cursor-mcp/oauth/cb":   true,
		"http://example.org/cb":                    false,
		"http://localhost.example.org/cb":          false,
		"https://user@example.org/cb":              false,
		"https://example.org/cb#x":                 false,
		"/relative":                                false,
		"javascript://x/%0aalert(document.domain)": false,
		"JavaScript://x/%0aalert(1)":               false,
		"data://x/y":                               false,
		"javascript:alert(1)":                      false,
	} {
		if err := checkRedirectURI(uri); (err == nil) != ok {
			t.Errorf("%s : %v", uri, err)
		}
	}
}

func TestRedirectAllowed(t *testing.T) {
	registered := []string{"https://claude.ai/cb", "http://localhost/callback"}
	for uri, ok := range map[string]bool{
		"https://claude.ai/cb":            true,
		"http://localhost:51234/callback": true,
		"https://claude.ai:8443/cb":       false,
		"https://claude.ai/cb/../x":       false,
		"https://claude.ai/cb?x=1":        false,
		"http://localhost:51234/other":    false,
		"http://127.0.0.1:51234/callback": false,
		"http://a@localhost:1/callback":   false,
		"":                                false,
	} {
		if got := redirectAllowed(registered, uri); got != ok {
			t.Errorf("%q : %t", uri, got)
		}
	}
}

func TestCleanClientName(t *testing.T) {
	for in, want := range map[string]string{
		"Claude": "Claude", "  ": "MCP client", "a\u202eb\n": "ab", "مساعد": "مساعد",
	} {
		if got := cleanClientName(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}
