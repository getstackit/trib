package depot

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	t.Chdir(t.TempDir())
	f, err := os.CreateTemp(".", "report")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	t.Setenv(Report, f.Name())
	srv := httptest.NewServer(&service{dir: t.TempDir(), secret: password, limit: 1 << 20, slots: make(chan struct{}, 2)})
	store := Open(Access(srv.URL, password, "one"))
	run := func() {
		t.Helper()
		if err := Build(t.Context(), store, "example", "output", nil, func() error {
			time.Sleep(2 * time.Millisecond)
			return os.WriteFile("output", []byte("ready"), 0600)
		}); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove("output"); err != nil {
			t.Fatal(err)
		}
	}
	run()
	run()
	srv.Close()
	run()
	got := Read(f)
	if len(got) != 3 || got[0].Result != "miss" || got[1].Result != "hit" || got[1].Build == 0 || got[1].Build != got[0].Build || got[1].Used != got[0].Bytes || got[1].Limit != 1<<20 || got[2].Reason != "unavailable" {
		t.Fatalf("%+v", got)
	}
	if len(Read(strings.NewReader(`{"result":"hit","bytes":-1}{"result":"hit","pack":"not a pack"}`))) != 0 {
		t.Fatal("accepted invalid measurements")
	}
}
