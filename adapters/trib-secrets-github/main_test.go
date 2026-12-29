package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIssue(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "app.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(keyFile, file)
	t.Setenv(appID, "42")
	for _, level := range []string{"read", "write"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.URL.Path != "/app/installations/123/access_tokens" ||
				!strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ey") {
				t.Error("unexpected GitHub request")
			}
			var body map[string]any
			want := map[string]any{"repository_ids": []any{float64(456)}, "permissions": map[string]any{"contents": level}}
			if json.NewDecoder(r.Body).Decode(&body) != nil || !reflect.DeepEqual(body, want) {
				t.Error("wrong repository or permissions")
			}
			w.Write([]byte(`{"token":"short-lived"}`))
		}))
		got, err := issue(t.Context(), s.URL, "123/456/"+level)
		s.Close()
		if err != nil || got.Value != "short-lived" {
			t.Fatal("missing token", err)
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"private details","token":"private token"}`))
	}))
	defer s.Close()
	got, err := issue(t.Context(), s.URL, "123/456/read")
	if err == nil || strings.Contains(err.Error(), "private") || got.Value != "" {
		t.Error("disclosed a failed response")
	}
}

func TestIssueRequiresAnExplicitScope(t *testing.T) {
	for _, ref := range []string{"", "123/456", "0/456/write", "123/0/read", "123/456/admin", "123/456/read/all", "123/../write", "123/456,789/read"} {
		if _, err := issue(t.Context(), "", ref); err == nil || !strings.Contains(err.Error(), "expected") && !strings.Contains(err.Error(), "invalid") {
			t.Errorf("did not reject %q before signing", ref)
		}
	}
}
