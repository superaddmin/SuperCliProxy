package claude

import (
	"net/url"
	"testing"
)

func TestGenerateAuthURLUsesIPv4LoopbackRedirectURI(t *testing.T) {
	auth := &ClaudeAuth{}
	pkceCodes := &PKCECodes{CodeChallenge: "challenge"}

	authURL, _, err := auth.GenerateAuthURL("state-1", pkceCodes)
	if err != nil {
		t.Fatalf("GenerateAuthURL() error = %v", err)
	}

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	if got := parsed.Query().Get("redirect_uri"); got != RedirectURI {
		t.Fatalf("redirect_uri = %q, want %q", got, RedirectURI)
	}
}
