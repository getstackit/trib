package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

// One word so the environment prefixes of two providers never overlap.
var providerName = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

func (r secretRule) validSource() bool {
	if r.Env != "" {
		return secretKey.MatchString(r.Env) && r.Provider == "" && r.Ref == ""
	}
	return providerName.MatchString(r.Provider) && strings.TrimSpace(r.Ref) != ""
}

func (r secretRule) available() bool {
	if r.Env != "" {
		return os.Getenv(secretPrefix+r.Env) != ""
	}
	path, err := exec.LookPath("trib-secrets-" + r.Provider)
	return err == nil && filepath.IsAbs(path)
}

type providerOutput struct{ buf bytes.Buffer }

func (o *providerOutput) Write(p []byte) (int, error) {
	if o.buf.Len()+len(p) > 64<<10 {
		return 0, io.ErrShortWrite
	}
	return o.buf.Write(p)
}

// A provider runs outside the checkout, with only its own credentials.
// Never return diagnostics from the provider or the decoder. Either may
// contain the secret, a private reference or a bootstrap credential.
func (r secretRule) value(ctx context.Context) string {
	if r.Env != "" {
		return os.Getenv(secretPrefix + r.Env)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := (&Local{}).command(ctx, "/", nil, "trib-secrets-"+r.Provider)
	if !filepath.IsAbs(cmd.Path) {
		return ""
	}
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	prefix := adapter.ProviderPrefix + strings.ToUpper(r.Provider) + "_"
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, prefix) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	data, err := json.Marshal(adapter.SecretRequest{Version: adapter.Version, Ask: "secret", Ref: r.Ref})
	if err != nil {
		return ""
	}
	var output providerOutput
	cmd.Stdin, cmd.Stdout = bytes.NewReader(data), &output
	if _, _, err := finish(ctx, cmd); err != nil || ctx.Err() != nil {
		return ""
	}
	var answer adapter.SecretAnswer
	if adapter.Read(output.buf.Bytes(), &answer) != nil {
		return ""
	}
	return answer.Value
}
