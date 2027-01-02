package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/httpx"
	"github.com/getstackit/trib/internal/server"
	"github.com/getstackit/trib/internal/ui"
)

// Serve runs the host and its page until ctx is cancelled.
func (h *Host) Serve(ctx context.Context, addr string) error {
	password, variable := h.Password, engine.PasswordVariable
	if h.Watching != nil {
		password, variable = h.PoolPassword, engine.WorkPasswordVariable
	} else if err := httpx.CheckPassword(password, variable); err != nil {
		return err
	}
	if err := h.openPeople(ctx); err != nil {
		return err
	}
	listener, err := httpx.Listen(addr, password, variable)
	if err != nil {
		return err
	}
	var workers net.Listener
	if h.Workers != "" {
		workers, err = httpx.Listen(h.Workers, h.PoolPassword, engine.WorkPasswordVariable)
		if err != nil {
			listener.Close()
			return err
		}
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	// Keep both listeners open while the watchers drain their checks.
	var servers []*http.Server
	results := make(chan error, 2)
	serve := func(l net.Listener, handler http.Handler) {
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: httpx.IdleTimeout, MaxHeaderBytes: httpx.MaxHeaderBytes}
		servers = append(servers, srv)
		go func() {
			results <- srv.Serve(l)
			stop()
		}()
	}
	serve(listener, h.Handler())
	if workers != nil {
		serve(workers, h.forWorkers())
	}
	fmt.Fprintf(h.Out, "looking after its projects at http://%s, %d so far\n", listener.Addr(), len(h.Projects()))
	h.Run(ctx)
	for _, srv := range servers {
		srv.Close()
	}
	for range servers {
		if err := <-results; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}

// Status is what the page shows about a project.
type Status struct {
	Project
	Problem string `json:"problem,omitempty"` // why it doesn't run
	Work    *Work  `json:"work,omitempty"`    // nothing if its trib watch runs elsewhere
}

// Work is what a worker needs.
type Work struct {
	Automatic bool   `json:"automatic,omitempty"`
	Path      string `json:"path,omitempty"`
	Password  string `json:"password,omitempty"`
}

// Handler answers for the page, for each project's page under /p/, and for their workers.
func (h *Host) Handler() http.Handler {
	if h.Watching != nil {
		return h.forWorkers()
	}
	files := ui.Host
	mux := http.NewServeMux()
	mux.Handle("/", h.first(files))
	mux.Handle("/page/", http.StripPrefix("/page/", http.FileServerFS(ui.Dashboard)))
	mux.HandleFunc("GET /projects.json", func(w http.ResponseWriter, r *http.Request) {
		all := []Status{}
		for _, p := range h.Projects() {
			if h.people != nil && !h.people.Sees(r, p.Name) {
				continue
			}
			s := Status{Project: p}
			if r := h.runner(p.Name); r != nil {
				_, _, s.Problem = r.at()
			}
			if h.people != nil {
				// The project list has no setup controls when people sign in.
				s.Project = Project{Name: p.Name, Landing: p.Landing}
				if s.Problem != "" {
					s.Problem = "not running"
				}
			} else if h.Workers != "" {
				s.Work = &Work{Automatic: true}
			} else if !h.OnlyPages {
				s.Work = &Work{Path: "p/" + p.Name, Password: h.WorkPassword(p.Name)}
			}
			all = append(all, s)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(all)
	})
	if !h.OnlyPages {
		h.addChanges(mux)
	}
	h.addUpdates(mux)
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		panic(err)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(server.SignedInAs(index, r))
	})
	mux.HandleFunc("/p/{name}/", h.toPage)
	mux.HandleFunc("GET /p/{name}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/p/"+url.PathEscape(r.PathValue("name"))+"/", http.StatusSeeOther)
	})

	// These have checks of their own: workers have a password for their project, and what the
	// forge sends is signed.
	open := http.NewServeMux()
	open.HandleFunc("POST /p/{name}/hooks/forge", h.fromForge)
	if h.OnlyPages {
		open.HandleFunc("POST /hooks/forge", h.toFirst(h.fromForge))
	} else {
		if h.Workers == "" {
			open.HandleFunc("/p/{name}/work/", h.toWork)
		}
		open.HandleFunc("POST /hooks/{id}", h.hook)
	}
	open.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	open.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		if engine.Version() == "" {
			http.Error(w, "unknown", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, engine.Version())
	})
	if h.people != nil {
		signs := http.NewServeMux()
		h.people.Add(signs)
		for _, path := range []string{"/sign-in", "/signed-in", "/sign-out", "/page.css", "/styles/{file}", "/parts/account.css", "/favicon.svg", "/icon.png"} {
			open.Handle(path, signs)
		}
		// A project's page asks for this below its own address.
		open.HandleFunc("POST /p/{name}/sign-out", func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = "/sign-out"
			signs.ServeHTTP(w, r)
		})
	}
	// The browser adds the password by itself, so another site could send something along.
	sameSite := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.Password == "" && !httpx.LoopbackHost(r.Host) {
			// Another site can point its own name at this machine.
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		if _, pattern := open.Handler(r); pattern != "" {
			if h.people != nil {
				httpx.PageHeaders(w.Header(), "'none'")
			}
			open.ServeHTTP(w, r)
			return
		}
		if h.people != nil {
			if !strings.HasPrefix(r.URL.Path, "/p/") {
				httpx.PageHeaders(w.Header(), "'none'")
			}
			h.people.Let(w, r, sameSite)
			return
		}
		if _, given, _ := r.BasicAuth(); h.Password != "" && !httpx.SameSecret(given, h.Password) {
			httpx.RequirePassword(w)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/p/") { // those say it themselves
			httpx.PageHeaders(w.Header(), "'self'")
		}
		sameSite.ServeHTTP(w, r)
	})
}

// addChanges adds what people can change on the page.
func (h *Host) addChanges(mux *http.ServeMux) {
	for _, method := range []string{"GET", "POST"} {
		mux.HandleFunc(method+" /projects/{name}/try", func(w http.ResponseWriter, r *http.Request) {
			run := h.runner(r.PathValue("name"))
			if run == nil {
				http.NotFound(w, r)
				return
			}
			_, work, problem := run.at()
			// The watcher flushes progress as soon as it has the draft.
			// On HTTP/1 a flush would close the incoming body while the
			// proxy's writer can still be checking for EOF.
			if r.Method == http.MethodPost {
				_ = http.NewResponseController(w).EnableFullDuplex()
			}
			h.pass(w, r, work, problem, func(out *http.Request) {
				out.URL.Path = "/try"
				out.SetBasicAuth("host", h.within)
			})
		})
	}
	mux.HandleFunc("PUT /projects/{name}", func(w http.ResponseWriter, r *http.Request) {
		var p Project
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&p); err != nil {
			http.Error(w, "that isn't a project", http.StatusBadRequest)
			return
		}
		p.Name = r.PathValue("name")
		if err := h.Put(p); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrOther) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /projects/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := h.Drop(r.PathValue("name")); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /connect", h.connect)
	mux.HandleFunc("GET /connected", h.connected)
	mux.HandleFunc("GET /connections.json", h.connections)
	mux.HandleFunc("DELETE /connections/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := h.Disconnect(r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// first answers with the host's own files. A page that began with one project had that at the
// top, so links to it from then and its trib watch still get there.
func (h *Host) first(files fs.FS) http.Handler {
	own := http.FileServerFS(files)
	if !h.OnlyPages {
		return own
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(files, strings.TrimPrefix(r.URL.Path, "/")); r.URL.Path == "/" || err == nil {
			own.ServeHTTP(w, r)
			return
		}
		h.toFirst(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && server.IsView(strings.TrimPrefix(r.URL.Path, "/p/"+r.PathValue("name"))) {
				http.Redirect(w, r, r.URL.RequestURI(), http.StatusSeeOther)
				return
			}
			h.toPage(w, r)
		})(w, r)
	})
}

// toFirst has next answer for the first project, as if its name was in the path.
func (h *Host) toFirst(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		all := h.Projects()
		if len(all) == 0 {
			http.NotFound(w, r)
			return
		}
		r = r.Clone(r.Context())
		r.URL.Path, r.URL.RawPath = "/p/"+all[0].Name+r.URL.Path, ""
		r.SetPathValue("name", all[0].Name)
		next(w, r)
	}
}

func (h *Host) runner(name string) *runner {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running[name]
}

// toPage passes a request on to a project's page, as whoever sent it.
func (h *Host) toPage(w http.ResponseWriter, r *http.Request) {
	run := h.runner(r.PathValue("name"))
	if run == nil || h.people != nil && !server.LetInFor(r, r.PathValue("name")) {
		http.Error(w, "there is no such project", http.StatusNotFound)
		return
	}
	page, _, problem := run.at()
	who, _, _ := r.BasicAuth()
	h.pass(w, r, page, problem, func(out *http.Request) {
		out.SetBasicAuth(who, h.within)
		server.PassOn(out, r)
	})
}

// fromForge passes on what a forge sends to a project's page, which looks at the signature.
// Anyone can send something here, so every refusal is the same: it doesn't tell which
// projects there are, or how they are doing.
func (h *Host) fromForge(w http.ResponseWriter, r *http.Request) {
	refuse := func(w http.ResponseWriter) {
		http.Error(w, "this wasn't accepted, and the page of trib host may say why", http.StatusUnauthorized)
	}
	to := ""
	if run := h.runner(r.PathValue("name")); run != nil {
		to, _, _ = run.at()
	}
	if to == "" {
		refuse(w)
		return
	}
	proxy := h.proxy(to, func(out *http.Request) { out.Header.Del("Authorization") })
	proxy.ModifyResponse = func(res *http.Response) error {
		if res.StatusCode >= http.StatusBadRequest {
			return errors.New(res.Status)
		}
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { refuse(w) }
	proxy.ServeHTTP(w, r)
}

// toWork passes on what a worker sends. The project's trib watch looks at its password, but
// nobody without one gets to know which projects there are.
func (h *Host) toWork(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	run := h.runner(name)
	if run == nil || !h.worksFor(r, run.project) {
		http.Error(w, "wrong password", http.StatusUnauthorized)
		return
	}
	_, work, problem := run.at()
	h.pass(w, r, work, problem, func(out *http.Request) { out.SetBasicAuth("trib-work", h.WorkPassword(name)) })
}

func (h *Host) pass(w http.ResponseWriter, r *http.Request, to, problem string, change func(*http.Request)) {
	if to == "" {
		http.Error(w, "this project isn't running: "+problem, http.StatusServiceUnavailable)
		return
	}
	proxy := h.proxy(to, change)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if r.Context().Err() == nil {
			http.Error(w, "this project isn't answering: "+err.Error(), http.StatusBadGateway)
		}
	}
	proxy.ServeHTTP(w, r)
}

// proxy passes requests on to one of a project's programs, without the /p/<name> in front.
func (h *Host) proxy(to string, change func(*http.Request)) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		FlushInterval: -1, // news and progress come a line at a time
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme, p.Out.URL.Host = "http", to
			_, path, _ := strings.Cut(strings.TrimPrefix(p.In.URL.Path, "/p/"), "/")
			p.Out.URL.Path, p.Out.URL.RawPath = "/"+path, ""
			if change != nil {
				change(p.Out)
			}
		},
	}
}
