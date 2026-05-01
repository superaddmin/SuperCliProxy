package gemini

import "testing"

func TestCallbackURLUsesIPv4LoopbackHost(t *testing.T) {
	callbackURL := buildCallbackURL(DefaultCallbackPort)
	want := "http://127.0.0.1:8085/oauth2callback"
	if callbackURL != want {
		t.Fatalf("callbackURL = %q, want %q", callbackURL, want)
	}
}
