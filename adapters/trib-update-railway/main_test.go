package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/railway"
)

func TestUpdate(t *testing.T) {
	const live = `{"data":{"projectToken":{"environmentId":"env","environment":{"serviceInstances":{"edges":[
 {"node":{"serviceId":"h","serviceName":"Host","source":{"image":"ghcr.io/getstackit/trib:0.9.0"}}},
 {"node":{"serviceId":"w","serviceName":"Worker","source":{"image":"ghcr.io/getstackit/trib-worker:0.9.0"}}}
 ]}}},"environmentStagedChanges":null}}`
	for _, tc := range []struct {
		name, tag, apply, replace, with string
		token, fail, change             bool
	}{
		{"discover", "v0.10.0", "", "", "", false, false, false},
		{"current", "v0.9.0", "", "", "", true, false, false},
		{"prerelease", "v0.10.0-rc1", "", "", "", true, true, false},
		{"malformed", "v0.10", "", "", "", true, true, false},
		{"older", "v0.8.0", "0.8.0", "", "", true, true, false},
		{"stale", "v0.10.1", "0.10.0", "", "", true, true, false},
		{"no token", "v0.10.0", "0.10.0", "", "", false, true, false},
		{"different environment", "v0.10.0", "0.10.0", `"env"`, `"another"`, true, true, false},
		{"different host", "v0.10.0", "0.10.0", `"h"`, `"x"`, true, true, false},
		{"staged", "v0.10.0", "0.10.0", "null", `{"status":"STAGED"}`, true, true, false},
		{"custom worker", "v0.10.0", "0.10.0", "trib-worker", "mine", true, true, false},
		{"mixed", "v0.10.0", "0.10.0", "worker:0.9.0", "worker:0.8.0", true, true, false},
		{"both", "v0.10.0", "0.10.0", "", "", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				token := r.Header.Get("Project-Access-Token")
				if r.URL.Path == "/latest" {
					if token != "" {
						t.Error("token sent to release server")
					}
					fmt.Fprintf(w, `{"tag_name":%q}`, tc.tag)
					return
				}
				var q struct {
					Query     string
					Variables map[string]any
				}
				if err := json.NewDecoder(r.Body).Decode(&q); err != nil || token != "secret" || q.Variables["id"] != "env" {
					t.Error("wrong request")
				}
				if strings.Contains(q.Query, "projectToken") {
					fmt.Fprint(w, strings.Replace(live, tc.replace, tc.with, 1))
					return
				}
				writes++
				var want any
				if err := json.Unmarshal([]byte(`{"services":{"h":{"source":{"image":"ghcr.io/getstackit/trib:0.10.0"}},"w":{"source":{"image":"ghcr.io/getstackit/trib-worker:0.10.0"}}}}`), &want); err != nil {
					t.Error(err)
				}
				if !strings.Contains(q.Query, "environmentPatchCommit(") || !reflect.DeepEqual(q.Variables["patch"], want) {
					t.Errorf("unexpected write %+v", q)
				}
				fmt.Fprint(w, `{"data":{"environmentPatchCommit":"ok"}}`)
			}))
			defer srv.Close()
			u := updater{railway.Client{API: srv.URL}, "env", "h"}
			if tc.token {
				u.api.Token = "secret"
			}
			got, err := u.update(t.Context(), adapter.UpdateRequest{Current: "0.9.0", Apply: tc.apply}, srv.URL+"/latest")
			srv.Close()
			if (err != nil) != tc.fail || (writes == 1) != tc.change || writes > 1 {
				t.Fatalf("writes %d, answer %+v, err %v", writes, got, err)
			}
			if !tc.fail && tc.tag == "v0.10.0" && (got.Latest != "0.10.0" || got.CanApply != tc.token || !strings.Contains(got.Guide, tc.tag) || !strings.Contains(got.Notes, tc.tag)) {
				t.Fatal(got)
			}
			if tc.tag == "v0.9.0" && got.Latest != "" {
				t.Fatal(got)
			}
		})
	}
}
