// Package host runs trib for several projects on one machine, behind one address.
//
// Each project gets a trib watch and a trib serve of its own, as separate programs. So trouble
// with one project leaves the others alone. This package keeps them running, and passes
// requests on to the right one. It never runs a project's checks: workers do, and those only
// get to see their own project.
package host

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/held"
	"github.com/getstackit/trib/internal/httpx"
	"github.com/getstackit/trib/internal/server"
)

// Project is a repository that a host looks after.
type Project struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Landing says whether trib lands work there, or only checks what others put on main.
	Landing bool `json:"landing"`
	// Connection is the one that gets into the repository, or empty if git does by itself.
	Connection string `json:"connection,omitempty"`
}

func (p Project) validate() error {
	if !config.ValidName(p.Name) || len(p.Name) > 60 {
		return fmt.Errorf("a project's name must be lowercase letters, digits, - or _, not %q", p.Name)
	}
	if strings.ContainsFunc(p.URL, func(r rune) bool { return r <= ' ' || r == 0x7f }) || strings.HasPrefix(p.URL, "-") {
		return fmt.Errorf("%q isn't the address of a repository", p.URL)
	}
	if filepath.IsAbs(p.URL) {
		return nil
	}
	if u, err := url.Parse(p.URL); err == nil && u.Host != "" && u.Path != "" && slices.Contains([]string{"https", "ssh", "file"}, u.Scheme) {
		if _, secret := u.User.Password(); secret {
			return errors.New("leave the password out of the repository's address, because the page shows that")
		}
		return nil
	}
	if at, path, ok := strings.Cut(p.URL, ":"); ok && at != "" && path != "" && !strings.ContainsAny(at, "/") && !strings.HasPrefix(path, ":") && !strings.HasPrefix(path, "//") {
		return nil // git@example.com:owner/project.git
	}
	return fmt.Errorf("%q isn't the address of a repository, such as https://example.com/you/project.git", p.URL)
}

// Options says how to run a host.
type Options struct {
	Dir      string // where it keeps its settings and clones
	Password string // for the page, or empty if only this machine can reach it
	Out      io.Writer
	// Program is the trib to run for each project.
	Program string
	// Connector is the adapter that connects accounts, or empty if there is none.
	Connector string
	// Only the update adapter gets this token.
	Updater, UpdateToken string
	// OnlyPages is for projects whose trib watch runs elsewhere. Then the projects are always
	// those that it starts with, and nothing about them can be changed on the page.
	OnlyPages bool
	// People is the adapter that people sign in with, or empty if they all use the password. It
	// is only for OnlyPages, since anybody who can look at one project could change the others.
	People string
	// Public has the names of the projects that anyone can look at without signing in.
	Public []string
	// Watching is for a host that runs a trib watch for each project and has no page, or nil. The
	// projects are those that it starts with, and work lands there if Flags say so.
	Watching *Watching
	// Shared is how the names of the adapters' variables begin that all projects get, such as
	// those of the forge that has them all. The rest, such as a token that can deploy, are only
	// for the watcher that Deploys names, and for none if it is empty. Use the exact
	// repository address on a host whose projects can change, a project name with -watch.
	Shared  string
	Deploys string
	// Workers is a separate, private listener for workers on a host with a dashboard.
	// With -watch, workers use the main listener instead.
	Workers      string
	PoolPassword string // for the workers that -scale manages
	WorkPools    string // optional project allowlists for -watch
	// Scale limits the workers using PoolPassword, and ScaleWith names the
	// adapter that starts and stops them, or empty.
	Scale     engine.Scale
	ScaleWith string
}

// Watching says how to run the trib watch of each project.
type Watching struct {
	Flags []string // for each trib watch
	// Page is the address of the page that has all of these projects, or empty. The first one
	// is at the top there too, since it may have been there alone before.
	Page string
	// StatusPage is where people find that page, which each trib watch links to on the forge, or
	// empty if it doesn't say there how work is doing.
	StatusPage string
	// PagePassword opens that page.
	PagePassword string
}

// fixed says whether the projects are those that it starts with, so that there is nothing to
// remember and nobody can change them on the page.
func (o Options) fixed() bool { return o.OnlyPages || o.Watching != nil }

// settings is what a host remembers, in host.json.
type settings struct {
	// Secret is what the workers' passwords are made from.
	Secret      string       `json:"secret"`
	Projects    []Project    `json:"projects"`
	Connections []Connection `json:"connections,omitempty"`
}

// Host looks after projects.
type Host struct {
	Options
	out   *lines
	pools []workerPool
	// within is a password that only the host and the programs it runs know.
	within string

	changing sync.Mutex // held while a project is added, changed or removed
	mu       sync.Mutex
	settings settings
	running  map[string]*runner
	ctx      context.Context  // set once Run has started
	starting map[string]start // people who are connecting an account, by state

	people *server.People // nil if nobody signs in

	hooks chan struct{} // has a place for each one that is looked at
}

const settingsFile = "host.json"

// Open reads the settings in a folder, or starts with none.
func Open(o Options) (*Host, error) {
	if o.Workers != "" && o.fixed() {
		return nil, errors.New("-workers doesn't go with -pages or -watch")
	}
	if o.Workers == "" && o.Watching == nil {
		o.PoolPassword = ""
	} else {
		if o.PoolPassword == "" {
			return nil, fmt.Errorf("workers need a password in %s", engine.WorkPasswordVariable)
		}
		if err := httpx.CheckPassword(o.PoolPassword, engine.WorkPasswordVariable); err != nil {
			return nil, err
		}
		if o.Workers != "" && o.Password == o.PoolPassword {
			return nil, errors.New("give the page and the workers different passwords")
		}
	}
	pools, err := o.workerPools()
	if err != nil {
		return nil, err
	}
	o.WorkPools = ""
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return nil, err
	}
	o.Dir = dir
	h := &Host{Options: o, pools: pools, out: &lines{to: o.Out}, within: random(), running: map[string]*runner{},
		starting: map[string]start{}, hooks: make(chan struct{}, hooksAtOnce)}
	if o.fixed() { // so there is nothing to remember
		h.settings.Secret = random()
		return h, nil
	}
	data, err := os.ReadFile(filepath.Join(o.Dir, settingsFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		h.settings.Secret = random()
		return h, h.save(h.settings)
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(data, &h.settings); err != nil {
		return nil, fmt.Errorf("reading %s: %w", settingsFile, err)
	}
	if len(h.settings.Secret) < 20 {
		return nil, fmt.Errorf("%s has no secret", settingsFile)
	}
	for _, p := range h.settings.Projects {
		if err := p.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", settingsFile, err)
		}
	}
	return h, nil
}

func random() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (h *Host) save(s settings) error {
	if h.fixed() {
		return nil
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return replace(filepath.Join(h.Dir, settingsFile), append(data, '\n'))
}

// WorkPassword is what a project's workers need. It says nothing about another project's.
func (h *Host) WorkPassword(name string) string {
	h.mu.Lock()
	secret := h.settings.Secret
	h.mu.Unlock()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("work for " + name))
	return hex.EncodeToString(mac.Sum(nil))[:40]
}

// Projects returns all of them, by name.
func (h *Host) Projects() []Project {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.settings.Projects)
}

// ErrOther means that a project's name is taken.
var ErrOther = errors.New("there is another project with that name")

// Put adds a project, or changes whether trib lands work there.
func (h *Host) Put(p Project) error {
	if err := p.validate(); err != nil {
		return err
	}
	if len(h.pools) != 0 && !slices.ContainsFunc(h.pools, func(pool workerPool) bool { return pool.allows(p) }) {
		return fmt.Errorf("%s has no worker pool for this repository as %s", engine.WorkPoolsVariable, p.Name)
	}
	h.changing.Lock()
	defer h.changing.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.settings
	if p.Connection != "" && !slices.ContainsFunc(next.Connections, func(c Connection) bool { return c.ID == p.Connection }) {
		return errors.New("there is no such connection")
	}
	next.Projects = slices.Clone(next.Projects)
	if i := slices.IndexFunc(next.Projects, func(o Project) bool { return o.Name == p.Name }); i >= 0 {
		if next.Projects[i].URL != p.URL {
			return fmt.Errorf("%w: %s is %s", ErrOther, p.Name, next.Projects[i].URL)
		}
		if next.Projects[i] == p {
			return nil
		}
		next.Projects[i] = p
	} else {
		next.Projects = append(next.Projects, p)
	}
	if !h.fixed() { // whoever set those up chose their order
		slices.SortFunc(next.Projects, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	}
	if err := h.save(next); err != nil {
		return err
	}
	h.settings = next
	h.start(p)
	return nil
}

// Drop stops looking after a project. Its clone goes too, which has nothing that the
// repository doesn't.
func (h *Host) Drop(name string) error {
	h.changing.Lock() // or its clone could go after someone added it again
	defer h.changing.Unlock()
	h.mu.Lock()
	next := h.settings
	next.Projects = slices.DeleteFunc(slices.Clone(next.Projects), func(p Project) bool { return p.Name == name })
	if err := h.save(next); err != nil {
		h.mu.Unlock()
		return err
	}
	h.settings = next
	r := h.running[name]
	delete(h.running, name)
	h.mu.Unlock()
	if r != nil {
		r.stop()
	}
	if !config.ValidName(name) {
		return nil // there never was one
	}
	return errors.Join(os.RemoveAll(h.clone(name)), os.RemoveAll(h.loginFile(name)))
}

func (h *Host) clone(name string) string { return filepath.Join(h.Dir, "projects", name) }

// start runs a project the way it is set now.
func (h *Host) start(p Project) {
	held.Must(&h.mu)
	if h.ctx == nil || h.ctx.Err() != nil {
		return // Run starts them all
	}
	before := h.running[p.Name]
	h.running[p.Name] = h.run(h.ctx, p, before)
}

// Run looks after the projects until ctx is cancelled, and then until they have stopped.
func (h *Host) Run(ctx context.Context) {
	h.mu.Lock()
	h.ctx = ctx
	for _, p := range h.settings.Projects {
		h.start(p)
	}
	h.mu.Unlock()
	h.scale(ctx)
	<-ctx.Done()
	h.mu.Lock()
	all := h.running
	h.running = map[string]*runner{}
	h.mu.Unlock()
	for _, r := range all {
		<-r.done
	}
}

// environment is what the programs get: what this one has, but not its own passwords.
func (h *Host) environment(p Project, l *login, watch bool) []string {
	env := slices.DeleteFunc(withoutPasswords(), func(kv string) bool { return strings.HasPrefix(kv, adapter.LoginPrefix) })
	withhold := h.Watching != nil && p.Name != h.Deploys
	if h.scoped() {
		withhold = !watch || h.Deploys == "" || p.URL != h.Deploys
	}
	if withhold {
		env = slices.DeleteFunc(env, h.toDeploy)
	}
	if l != nil {
		env = append(env, l.env...)
	}
	page := h.within
	if h.Watching != nil {
		page = h.Watching.PagePassword
	}
	env = append(env, engine.SecretProjectVariable+"="+p.Name, "TRIB_PASSWORD="+page, "GIT_ALLOW_PROTOCOL=https:ssh:file", "GIT_TERMINAL_PROMPT=0")
	if h.OnlyPages {
		return env
	}
	return append(env, "TRIB_WORK_PASSWORD="+h.WorkPassword(p.Name))
}

// scoped keeps the old environment of a dashboard host unless it asks to
// separate credentials. A project name can be reused for another repository.
func (h *Host) scoped() bool {
	return !h.fixed() && (h.Shared != "" || h.Deploys != "")
}

// isFirst says whether a project is the one that addresses without a name lead to.
func (h *Host) isFirst(name string) bool {
	all := h.Projects()
	return len(all) > 0 && all[0].Name == name
}

// toDeploy is for what adapters are told, such as a token that can deploy: what one project
// deploys is no business of the others.
func (h *Host) toDeploy(kv string) bool {
	return strings.HasPrefix(kv, adapter.PrivatePrefix) && (h.Shared == "" || !strings.HasPrefix(kv, h.Shared))
}

// Withheld names the variables that no project gets, because Deploys names none.
func (h *Host) Withheld() (names []string) {
	if h.Deploys != "" {
		return nil
	}
	for _, kv := range os.Environ() {
		if name, value, _ := strings.Cut(kv, "="); value != "" && h.toDeploy(kv) && !strings.HasPrefix(name, adapter.LoginPrefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// get clones a project, if that hasn't been done.
func (h *Host) get(ctx context.Context, p Project, l *login) error {
	dir := h.clone(p.Name)
	if _, err := os.Stat(filepath.Join(dir, ".git", "HEAD")); err == nil {
		if l == nil {
			return nil
		}
		// It may have come without this connection.
		cmd := exec.CommandContext(ctx, "git", "config", "--replace-all", "credential.helper", l.helper())
		cmd.Dir, cmd.Env = dir, h.environment(p, l, false)
		return cmd.Run()
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	// Under another name until it is complete.
	part, err := os.MkdirTemp(filepath.Dir(dir), "."+p.Name+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(part)
	args := []string{"clone", "--quiet", "--no-checkout"}
	if l != nil {
		args = append(args, "--config", "credential.helper="+l.helper())
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--", p.URL, part)...)
	cmd.Env = h.environment(p, l, false)
	if said, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't clone %s: %s", p.URL, firstOf(strings.TrimSpace(string(said)), err.Error()))
	}
	return os.Rename(part, dir)
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
