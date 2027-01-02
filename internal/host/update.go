package host

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/adapterexec"
	"github.com/getstackit/trib/internal/engine"
)

const UpdateTokenVariable = "TRIB_UPDATE_TOKEN"

func (h *Host) update(ctx context.Context, current, apply string) (a adapter.UpdateAnswer, err error) {
	q := adapter.UpdateRequest{Ask: "update", Version: adapter.Version, Current: current, Apply: apply}
	err = adapterexec.Ask("update", q, &a, func(input []byte) ([]byte, error) {
		// Never pass project, login or dashboard secrets to the updater.
		env := []string{"PATH=" + os.Getenv("PATH"), UpdateTokenVariable + "=" + h.UpdateToken}
		for _, key := range []string{"TRIB_UPDATE_ENVIRONMENT", "TRIB_UPDATE_SERVICE"} {
			env = append(env, key+"="+os.Getenv(key))
		}
		cmd := adapterexec.Command{Program: h.Updater, Dir: h.Dir, Env: env, Limit: askLimit}
		data, failure := cmd.Run(ctx, input, (*exec.Cmd).Run)
		if failure != nil {
			return nil, errors.New("update failed")
		}
		return data, nil
	})
	return a, err
}

func (h *Host) addUpdates(mux *http.ServeMux) {
	current := engine.Version()
	if h.fixed() || h.Updater == "" || current == "" || h.Password == "" {
		mux.HandleFunc("GET /update.json", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		return
	}
	var mu sync.Mutex
	var until time.Time
	var offer adapter.UpdateAnswer
	var submitted bool
	mux.HandleFunc("GET /update.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mu.Lock()
		defer mu.Unlock()
		if time.Now().After(until) && !submitted {
			var err error
			offer, err = h.update(r.Context(), current, "")
			if err != nil {
				offer = adapter.UpdateAnswer{}
			}
			until = time.Now().Add(time.Hour)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			adapter.UpdateAnswer
			Current   string `json:"current"`
			Submitted bool   `json:"submitted"`
		}{offer, current, submitted})
	})
	mux.HandleFunc("POST /update/{version}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-Trib-Update") != current || submitted || !offer.CanApply || offer.Latest == "" || r.PathValue("version") != offer.Latest || time.Now().After(until) {
			http.Error(w, "Reload Projects and review the latest release.", http.StatusConflict)
			return
		}
		// Once confirmed, closing the tab must not interrupt the submission.
		a, err := h.update(context.WithoutCancel(r.Context()), current, offer.Latest)
		if err != nil || a.Latest != offer.Latest {
			until = time.Time{}
			http.Error(w, "Could not confirm the update. Check the token, both image versions and any staged changes before retrying.", http.StatusBadGateway)
			return
		}
		submitted = true
		w.WriteHeader(http.StatusAccepted)
	})
}
