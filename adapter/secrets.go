package adapter

import (
	"context"
	"errors"
	"os"
	"strings"
)

// ProviderPrefix is private to secret providers. Each gets only its own
// namespace, such as TRIB_PROVIDER_STORE_ for trib-secrets-store.
const ProviderPrefix = "TRIB_PROVIDER_"

// SecretRequest asks for the reference chosen by the operator.
type SecretRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`
	Ref     string `json:"ref"`
}

// SecretAnswer goes directly to the process about to run a step.
type SecretAnswer struct {
	Value string `json:"value"`
}

func (SecretAnswer) needs() string { return "value" }
func (a SecretAnswer) check() error {
	if strings.TrimSpace(a.Value) == "" || strings.ContainsRune(a.Value, 0) {
		return errors.New("invalid secret value")
	}
	return nil
}

// Secrets handles one request to a secret provider.
func Secrets(answer func(context.Context, SecretRequest) (SecretAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "secret", answer) })
}
