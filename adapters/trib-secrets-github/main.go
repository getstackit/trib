// Command trib-secrets-github issues a GitHub App installation token for
// one repository and one level of contents access per request.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

const (
	appID   = adapter.ProviderPrefix + "GITHUB_APP_ID"
	keyFile = adapter.ProviderPrefix + "GITHUB_KEY_FILE"
)

func main() {
	adapter.Secrets(func(ctx context.Context, request adapter.SecretRequest) (adapter.SecretAnswer, error) {
		return issue(ctx, github.At(github.Com).API, request.Ref)
	})
}

func issue(ctx context.Context, api, ref string) (adapter.SecretAnswer, error) {
	var empty adapter.SecretAnswer
	parts := strings.Split(ref, "/")
	if len(parts) != 3 || (parts[2] != "read" && parts[2] != "write") {
		return empty, errors.New("expected installation ID/repository ID/read or write")
	}
	installation, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || installation <= 0 {
		return empty, errors.New("invalid installation ID")
	}
	repo, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || repo <= 0 {
		return empty, errors.New("invalid repository ID")
	}
	id, file := os.Getenv(appID), os.Getenv(keyFile)
	if id == "" || !filepath.IsAbs(file) {
		return empty, errors.New("set " + appID + " and an absolute path in " + keyFile)
	}
	key, err := os.ReadFile(file)
	if err != nil {
		return empty, errors.New("cannot read the GitHub App key")
	}
	jwt, err := github.SignApp(id, string(key), time.Now())
	if err != nil {
		return empty, errors.New("cannot sign as the GitHub App")
	}
	as := github.Repo{API: api, Token: jwt}
	body := map[string]any{"repository_ids": []int64{repo}, "permissions": map[string]string{"contents": parts[2]}}
	var answer struct{ Token string }
	path := fmt.Sprintf("/app/installations/%d/access_tokens", installation)
	if err := as.Send(ctx, http.MethodPost, path, body, &answer); err != nil || answer.Token == "" {
		return empty, errors.New("GitHub did not issue an installation token")
	}
	return adapter.SecretAnswer{Value: answer.Token}, nil
}
