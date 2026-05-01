package iflow

import "testing"

func TestAuthorizationURLUsesIPv4LoopbackRedirectURI(t *testing.T) {
	auth := &IFlowAuth{}
	_, redirectURI := auth.AuthorizationURL("state-1", CallbackPort)
	want := "http://127.0.0.1:11451/oauth2callback"
	if redirectURI != want {
		t.Fatalf("redirectURI = %q, want %q", redirectURI, want)
	}
}
