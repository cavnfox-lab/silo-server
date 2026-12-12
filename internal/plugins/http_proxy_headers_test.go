package plugins

import (
	"net/http"
	"testing"
)

func TestForwardedRequestHeadersKeepsWebhookSignatures(t *testing.T) {
	h := http.Header{}
	h.Set("X-Signature-Ed25519", "abc")
	h.Set("X-Signature-Timestamp", "1700000000")
	h.Set("Content-Type", "application/json")
	h.Set("Authorization", "Bearer secret")
	h.Set("Cookie", "silo_session=1")
	h.Set("X-Silo-User-Id", "1")

	got := forwardedRequestHeaders(h)

	if got["X-Signature-Ed25519"] != "abc" || got["X-Signature-Timestamp"] != "1700000000" {
		t.Fatalf("signature headers not forwarded: %v", got)
	}
	if got["Content-Type"] != "application/json" {
		t.Fatalf("content type not forwarded: %v", got)
	}
	for _, name := range []string{"Authorization", "Cookie", "X-Silo-User-Id"} {
		if _, ok := got[name]; ok {
			t.Fatalf("%s must not reach the plugin: %v", name, got)
		}
	}
}
