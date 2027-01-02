// Package depot shares immutable build outputs between workers.
package depot

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"miren.dev/proof/constrain"
)

const Password = "TRIB_DEPOT_PASSWORD"
const maxObject = 256 << 20

// Workers can issue grants. A check can only use its own project's grant.
func Grant(secret, project string, until time.Time) string {
	scope := fmt.Sprintf("%x.%d", sha256.Sum256([]byte(project)), until.Unix())
	return scope + "." + signature(secret, scope)
}

func signature(secret, scope string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	io.WriteString(mac, "trib-depot-v1:"+scope)
	return hex.EncodeToString(mac.Sum(nil))
}

func authorize(secret, grant string) (string, bool) {
	project, rest, _ := strings.Cut(grant, ".")
	expiry, sig, _ := strings.Cut(rest, ".")
	until, err := strconv.ParseInt(expiry, 10, 64)
	return project, err == nil && until > time.Now().Unix() && validID(project) && hmac.Equal([]byte(sig), []byte(signature(secret, project+"."+expiry)))
}

func validID(id string) bool {
	if len(id) != 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

type service struct {
	dir, secret string
	limit       int64
	slots       chan struct{}
	mu          sync.Mutex // serialize publication and eviction, never transfers
	used        int64
	evicted     int64
	building    map[string]buildHint
}

func _() {
	var s service
	constrain.GuardedBy(&s.used, &s.mu)
	constrain.GuardedBy(&s.evicted, &s.mu)
	constrain.GuardedBy(&s.building, &s.mu)
}

// Avoid adding the next upload to the total until we know it will fit.
func fits(used, incoming, limit int64) bool {
	constrain.NoOverflow()
	constrain.Ensures(func(ok bool) bool { return !ok || (used >= 0 && incoming >= 0 && used <= limit && incoming <= limit) })
	if used < 0 || incoming < 0 || used > limit || incoming > limit {
		return false
	}
	return used <= limit-incoming
}

func (s *service) recoverStorage() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trim(0, true)
}

func Serve(ctx context.Context, addr, dir, secret string, limit int64) error {
	if len(secret) < 20 {
		return errors.New("set TRIB_DEPOT_PASSWORD to at least 20 random characters")
	}
	if dir == "" || limit <= 0 {
		return errors.New("depot needs a dedicated -dir and a positive -size-gib")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	s := &service{dir: dir, secret: secret, limit: limit, slots: make(chan struct{}, 8)}
	if err := s.recoverStorage(); err != nil {
		return err
	}
	server := &http.Server{Addr: addr, Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: time.Minute}
	defer context.AfterFunc(ctx, func() { server.Close() })()
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/health" {
		w.WriteHeader(http.StatusOK)
		return
	}
	grant, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	project, ok := authorize(s.secret, grant)
	if !ok || !bearer {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	key, ok := strings.CutPrefix(r.URL.Path, "/v1/")
	if !ok || !validID(key) {
		http.NotFound(w, r)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	path := filepath.Join(s.dir, project+"-"+key)
	start := time.Now()
	var n int64
	var status int
	s.mu.Lock()
	w.Header().Set("Trib-Depot-Used", strconv.FormatInt(s.used, 10))
	w.Header().Set("Trib-Depot-Limit", strconv.FormatInt(s.limit, 10))
	w.Header().Set("Trib-Depot-Evicted", strconv.FormatInt(s.evicted, 10))
	s.mu.Unlock()
	switch r.Method {
	case "GET":
		f, err := os.Open(path)
		var busy bool
		if os.IsNotExist(err) {
			f, busy = s.openAfterMiss(path, r.Header.Get(builderHeader))
		}
		if f == nil {
			if busy {
				w.Header().Set("Retry-After", "1")
			}
			status = http.StatusNotFound
			w.WriteHeader(status)
			break
		}
		defer f.Close()
		os.Chtimes(path, start, start)
		status = http.StatusOK
		w.Header().Set("Content-Type", "application/octet-stream")
		n, err = io.Copy(w, f)
		if err != nil {
			status = http.StatusInternalServerError
		}
	case "HEAD":
		status = http.StatusNotFound
		s.mu.Lock()
		// The lease can expire while the request waits for publication.
		renewed := s.renew(path, r.Header.Get(builderHeader), time.Now())
		s.mu.Unlock()
		if renewed {
			status = http.StatusNoContent
		}
		w.WriteHeader(status)
	case "PUT":
		n, status = s.put(path, r.Body)
		w.WriteHeader(status)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	slog.Info("Depot transfer", "method", r.Method, "status", status, "bytes", n, "elapsed_ms", time.Since(start).Milliseconds())
}

const (
	builderHeader = "Trib-Depot-Builder"
	buildLease    = 30 * time.Second
	buildWindow   = 90 * time.Second
)

type buildHint struct {
	owner           string
	until, deadline time.Time
}

// A PUT may have published and cleared the hint since the first open.
// Recheck under the publication lock before telling a worker to build.
func (s *service) openAfterMiss(path, owner string) (*os.File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, err := os.Open(path); !os.IsNotExist(err) {
		return f, false
	}
	return nil, s.buildingElsewhere(path, owner, time.Now())
}

// A miss is only a hint. Never require a claim to publish. Older clients
// and abandoned builds leave a short hint that no peer can extend.
func (s *service) buildingElsewhere(path, owner string, now time.Time) bool {
	constrain.Holds(func() *sync.Mutex { return &s.mu })
	if now.Before(s.building[path].until) {
		return true
	}
	if s.building == nil {
		s.building = make(map[string]buildHint)
	}
	const limit = 1024
	if len(s.building) >= limit {
		for k, hint := range s.building {
			if !now.Before(hint.until) {
				delete(s.building, k)
			}
		}
	}
	if len(s.building) < limit {
		if len(owner) > 64 {
			owner = ""
		}
		s.building[path] = buildHint{owner, now.Add(buildLease), now.Add(buildWindow)}
	}
	return false
}

func (s *service) renew(path, owner string, now time.Time) bool {
	constrain.Holds(func() *sync.Mutex { return &s.mu })
	hint := s.building[path]
	if owner == "" || owner != hint.owner || !now.Before(hint.until) {
		return false
	}
	hint.until = now.Add(buildLease)
	if hint.deadline.Before(hint.until) {
		hint.until = hint.deadline
	}
	s.building[path] = hint
	return true
}

func (s *service) put(path string, body io.Reader) (int64, int) {
	f, err := os.CreateTemp(s.dir, ".upload-")
	if err != nil {
		return 0, http.StatusInsufficientStorage
	}
	defer os.Remove(f.Name())
	maxSize := min(s.limit, int64(maxObject))
	n, err := io.Copy(f, io.LimitReader(body, maxSize+1))
	closed := f.Close()
	if err != nil || closed != nil || n == 0 {
		return n, http.StatusBadRequest
	}
	if n > maxSize {
		return n, http.StatusRequestEntityTooLarge
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(path); err == nil {
		return n, http.StatusNoContent
	}
	if !fits(s.used, n, s.limit) && (s.trim(n, false) != nil || !fits(s.used, n, s.limit)) {
		return n, http.StatusInsufficientStorage
	}
	if err := os.Link(f.Name(), path); err != nil {
		return n, http.StatusInsufficientStorage
	}
	delete(s.building, path)
	s.used += n
	return n, http.StatusCreated
}

// Recount after a restart and when full. Leave room for more than one upload.
func (s *service) trim(incoming int64, startup bool) error {
	constrain.Holds(func() *sync.Mutex { return &s.mu })
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	var files []os.FileInfo
	var used int64
	for _, e := range entries {
		if startup && strings.HasPrefix(e.Name(), ".upload-") {
			os.Remove(filepath.Join(s.dir, e.Name()))
			continue
		}
		scope, key, _ := strings.Cut(e.Name(), "-")
		if !validID(scope) || !validID(key) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			files = append(files, info)
			used += info.Size()
		}
	}
	s.used = used
	if fits(used, incoming, s.limit) {
		return nil
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, f := range files {
		if err := os.Remove(filepath.Join(s.dir, f.Name())); err != nil {
			return err
		}
		s.evicted++
		s.used -= f.Size()
		if fits(s.used, incoming, s.limit-s.limit/10) {
			break
		}
	}
	return nil
}
