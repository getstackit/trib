package cli

import (
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/config"
)

func TestDoctorReadsWhatChecksUse(t *testing.T) {
	const pinned = "FROM golang:1.27@sha256:abc AS tools\nFROM tools AS test\nFROM scratch\nFROM $BASE\n"
	docker := config.Check{Run: "docker build --target test ."}
	for name, c := range map[string]struct {
		check config.Check
		files map[string]string
		says  []string
	}{
		"nothing to say": {config.Check{Run: "go test ./..."}, map[string]string{"Dockerfile": "FROM golang"}, nil},
		"pinned":         {docker, map[string]string{"Dockerfile": pinned, ".dockerignore": "/.git/\n"}, nil},
		"moves":          {docker, map[string]string{"Dockerfile": "FROM --platform=linux/amd64 golang:1.27 AS test\n", ".dockerignore": ".git"}, []string{"golang:1.27 without a digest"}},
		"another file":   {config.Check{Run: "docker buildx build --file=ci/Dockerfile ."}, map[string]string{"ci/Dockerfile": "from node\n", ".dockerignore": ".git"}, []string{"ci/Dockerfile uses node"}},
		"sees .git":      {docker, map[string]string{"Dockerfile": pinned, ".dockerignore": ".github"}, []string{"Add .git to .dockerignore"}},
		"buildkit":       {config.Check{Run: "buildctl --addr x build --opt target=test"}, map[string]string{"Dockerfile": pinned}, []string{"Add .git"}},
	} {
		t.Run(name, func(t *testing.T) {
			said := checkAdvice(map[string]config.Check{"a": c.check, "b": c.check}, func(name string) string { return c.files[name] })
			if len(said) != len(c.says) {
				t.Fatalf("said %q, want %q", said, c.says)
			}
			for i, want := range c.says {
				if !strings.Contains(said[i], want) {
					t.Errorf("said %q, want %q", said[i], want)
				}
			}
		})
	}
}
