package main

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Go's minimizer replays every candidate from a clean Git fixture and
// checks the resulting observations against the same TLA+ transition
// relation as conformance. Compile the fixture once per fuzz worker.
func FuzzPublication(f *testing.F) {
	if os.Getenv("TRIB_FORMAL_FUZZ") != "1" {
		f.Skip("set TRIB_FORMAL_FUZZ=1 to run Git and TLX for every input")
	}
	const root = "../../.."
	r, err := tools("tlx")
	if err != nil {
		f.Fatal(err)
	}
	dir := f.TempDir()
	engine := filepath.Join(dir, "engine.test")
	build := exec.CommandContext(f.Context(), "go", "test", "-c", "-o", engine, "./internal/engine")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		f.Fatalf("%v: %s", err, out)
	}
	for _, src := range []string{"formal/Publication.tla", "formal/trace/PublicationTrace.tla", "formal/trace/PublicationTrace.cfg"} {
		if err := copyTo(filepath.Join(root, src), dir); err != nil {
			f.Fatal(err)
		}
	}
	f.Add([]byte{0, 0, 2, 3, 1})
	f.Add([]byte{1, 1, 1})
	f.Add([]byte{2, 0, 2, 3, 0, 2})
	f.Fuzz(func(t *testing.T, code []byte) {
		if len(code) > 13 {
			return
		}
		path := filepath.Join(t.TempDir(), "run.json")
		cmd := exec.CommandContext(t.Context(), engine, "-test.run=^TestPublicationTrace$", "-sim.publicationTrace="+path, "-sim.publicationSample=x"+hex.EncodeToString(code))
		cmd.Dir = filepath.Join(root, "internal/engine")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Git replay: %v\n%s", err, out)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.match(dir, "PublicationTrace", json.RawMessage(data), ""); err != nil {
			t.Fatalf("trace %s: %v", data, err)
		}
	})
}
