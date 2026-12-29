package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// hub is a made-up GitHub. It answers with what is in answers, and keeps what was sent.
type hub struct {
	answers map[string]string
	sent    []string
}

func (h *hub) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		body, _ := io.ReadAll(req.Body)
		h.sent = append(h.sent, req.Method+" "+req.URL.Path+" "+string(body))
		io.WriteString(w, `{"sha": "aaa"}`)
		return
	}
	answer, ok := h.answers[req.URL.Path]
	switch {
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	case answer == "forbidden":
		w.WriteHeader(http.StatusForbidden)
	default:
		io.WriteString(w, answer)
	}
}

func start(t *testing.T, answers map[string]string) (*hub, github.Repo) {
	h := &hub{answers: answers}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return h, github.Repo{API: server.URL}
}

const (
	ours   = `{"object": {"sha": "tag1", "type": "tag"}}`
	peeled = `{"object": {"sha": "c1", "type": "commit"}}`
	out    = `{"tag_name": "v1.4.0", "html_url": "https://x/v1.4.0"}`
)

func TestDeploy(t *testing.T) {
	runs := func(status, conclusion string) string {
		data, _ := json.Marshal(map[string]any{"workflow_runs": []map[string]string{{"name": "Release", "status": status, "conclusion": conclusion, "html_url": "https://x/run"}}})
		return string(data)
	}
	for name, c := range map[string]struct {
		version          string
		answers          map[string]string
		state, why, sent string
	}{
		"no version":        {"", nil, adapter.Failed, "needs a version", ""},
		"trib's own tag":    {"confidence/fast", nil, adapter.Failed, "isn't a version", ""},
		"a new tag":         {"v1.4.0", nil, adapter.Deploying, "waiting for the release", `POST /git/tags {"message":"v1.4.0","object":"c1","tag":"v1.4.0","type":"commit"} POST /git/refs {"ref":"refs/tags/v1.4.0","sha":"aaa"}`},
		"taken":             {"v1.4.0", map[string]string{"/git/ref/tags/v1.4.0": `{"object": {"sha": "c0", "type": "commit"}}`}, adapter.Failed, "already there, for c0", ""},
		"being made":        {"v1.4.0", map[string]string{"/actions/runs": runs("in_progress", "")}, adapter.Deploying, "Release is making", ""},
		"failed":            {"v1.4.0", map[string]string{"/actions/runs": runs("completed", "failure")}, adapter.Failed, "ended with failure", ""},
		"no release":        {"v1.4.0", map[string]string{"/actions/runs": runs("completed", "success")}, adapter.Failed, "none of them made a release", ""},
		"can't see actions": {"v1.4.0", map[string]string{"/actions/runs": "forbidden"}, adapter.Deploying, "waiting", ""},
		"released":          {"v1.4.0", map[string]string{"/actions/runs": runs("completed", "success"), "/releases/tags/v1.4.0": out}, adapter.Deployed, "", ""},
		"nothing to see":    {"v1.4.0", map[string]string{"/actions/runs": "forbidden", "/releases/tags/v1.4.0": out}, adapter.Deployed, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			answers := map[string]string{"/git/tags/tag1": peeled}
			if name != "a new tag" {
				answers["/git/ref/tags/v1.4.0"] = ours
			}
			maps.Copy(answers, c.answers)
			h, repo := start(t, answers)
			a, err := deploy(t.Context(), repo, adapter.DeployRequest{Commit: "c1", With: map[string]string{"version": c.version}})
			if err != nil {
				t.Fatal(err)
			}
			if a.State != c.state || !strings.Contains(a.Why, c.why) || strings.Join(h.sent, " ") != c.sent {
				t.Errorf("%+v, sent %s", a, h.sent)
			}
		})
	}
}

func TestRunning(t *testing.T) {
	_, repo := start(t, map[string]string{"/releases/latest": out, "/git/ref/tags/v1.4.0": ours, "/git/tags/tag1": peeled})
	if a, err := running(t.Context(), repo); err != nil || len(a.Services) != 1 || a.Services[0].Commit != "c1" {
		t.Errorf("%+v, %v", a, err)
	}
	_, repo = start(t, nil)
	if a, err := running(t.Context(), repo); err != nil || len(a.Services) != 0 {
		t.Errorf("without a release: %+v, %v", a, err)
	}
}

func TestStableRelease(t *testing.T) {
	for _, test := range []struct {
		value, runs, state, why string
		create                  bool
	}{
		{"1.4.1", "{}", adapter.Deploying, "waiting", true},
		{"v1.4.1", "{}", adapter.Deploying, "waiting", true},
		{"1.4.1-rc.1", "{}", adapter.Failed, "stable version", false},
		{"v1.04.1", "{}", adapter.Failed, "stable version", false},
		{"1.4.0", "{}", adapter.Failed, "newer", false},
		{"1.3.0", "{}", adapter.Failed, "newer", false},
		{"1.4.1", "forbidden", adapter.Failed, "read access", false},
	} {
		h, repo := start(t, map[string]string{"/releases/latest": out, "/actions/runs": test.runs})
		got, err := deploy(t.Context(), repo, adapter.DeployRequest{Commit: "c1", With: map[string]string{"stable_version": test.value}})
		if err != nil || got.State != test.state || !strings.Contains(got.Why, test.why) || test.create != (len(h.sent) == 2 && strings.Contains(h.sent[1], "refs/tags/v1.4.1")) || (!test.create && len(h.sent) > 0) {
			t.Errorf("%s got %+v %v sent %v", test.value, got, err, h.sent)
		}
	}
}

func TestStableWaitsForDistribution(t *testing.T) {
	for _, runs := range []string{"forbidden", "{}", `{"workflow_runs":[{"name":"Release","status":"in_progress"}]}`} {
		_, repo := start(t, map[string]string{"/git/ref/tags/v1.4.0": ours, "/git/tags/tag1": peeled, "/releases/tags/v1.4.0": out, "/actions/runs": runs})
		got, err := deploy(t.Context(), repo, adapter.DeployRequest{Commit: "c1", With: map[string]string{"stable_version": "1.4.0"}})
		if err != nil || got.State != adapter.Deploying {
			t.Errorf("%s: %+v, %v", runs, got, err)
		}
	}
}
