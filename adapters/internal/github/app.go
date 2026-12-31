package github

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// SignApp makes the token that shows GitHub that this is an app, for the next minutes. issuer
// is the app's id or its client id, and key its private key as PEM. See
// https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app.
func SignApp(issuer, key string, now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(key))
	if block == nil {
		return "", errors.New("the app's key can't be read")
	}
	private, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		other, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		var ok bool
		if private, ok = other.(*rsa.PrivateKey); err2 != nil || !ok {
			return "", errors.New("the app's key can't be read") // and an error could show some of it
		}
	}
	claims, err := json.Marshal(map[string]any{"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(8 * time.Minute).Unix(), "iss": issuer})
	if err != nil {
		return "", err
	}
	part := base64.RawURLEncoding.EncodeToString
	text := part([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + part(claims)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(nil, private, crypto.SHA256, sum[:])
	return text + "." + part(signature), err
}

// TokenScope specifies which repositories and permissions an installation token needs.
type TokenScope struct {
	Repositories  []string          `json:"repositories,omitempty"`
	RepositoryIDs []int64           `json:"repository_ids,omitempty"`
	Permissions   map[string]string `json:"permissions"`
}

type InstallationToken struct {
	Token string
	Ends  time.Time `json:"expires_at"`
}

// IssueToken uses the app's signed credentials. Callers choose their own scope.
func (r Repo) IssueToken(ctx context.Context, installation int64, scope TokenScope) (InstallationToken, error) {
	var to InstallationToken
	if len(scope.Permissions) == 0 {
		return to, errors.New("missing installation token permissions")
	}
	path := fmt.Sprintf("/app/installations/%d/access_tokens", installation)
	if err := r.Send(ctx, http.MethodPost, path, scope, &to); err != nil {
		return InstallationToken{}, err
	}
	if to.Token == "" {
		return InstallationToken{}, errors.New("GitHub did not issue an installation token")
	}
	return to, nil
}
