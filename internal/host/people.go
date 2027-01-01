package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/server"
	"github.com/getstackit/trib/internal/ui"
)

// openPeople gets the adapter that people sign in with ready.
func (h *Host) openPeople(ctx context.Context) (err error) {
	if h.People == "" {
		if len(h.Public) > 0 {
			return errors.New("public projects are for a page that the others sign in to")
		}
		return nil
	}
	if !h.OnlyPages {
		return errors.New("people can only sign in to a host that just shows pages")
	}
	for _, name := range h.Public {
		if !slices.Contains(h.names(), name) {
			return fmt.Errorf("there is no project %q to make public", name)
		}
	}
	h.people, err = server.NewPeople(ctx, h.Password, h.askPeople, server.Projects{Names: h.names, At: h.projectAt, Public: func(name string) bool { return slices.Contains(h.Public, name) }})
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(h.People), err)
	}
	return nil
}

func (h *Host) names() []string {
	all := []string{}
	for _, p := range h.Projects() {
		all = append(all, p.Name)
	}
	return all
}

// projectAt says which project a path is about, and the path on its page. The list of projects
// is for everybody who can look at one of them.
func (h *Host) projectAt(path string) (name, within string) {
	if rest, ok := strings.CutPrefix(path, "/p/"); ok {
		name, within, _ = strings.Cut(rest, "/")
		return name, "/" + within
	}
	all := h.names()
	if len(all) == 0 || path == "/" || path == "/projects.json" || strings.HasPrefix(path, "/page/") || ownFile(path) {
		return "", path
	}
	return all[0], path // see first
}

func ownFile(path string) bool {
	_, err := fs.Stat(ui.Host, strings.TrimPrefix(path, "/"))
	return err == nil
}

// askPeople asks about a project in its clone, which knows where it came from.
func (h *Host) askPeople(ctx context.Context, project string, question any, answer adapter.Answer) error {
	dir := h.Dir
	if project != "" {
		if !slices.Contains(h.names(), project) {
			return fmt.Errorf("there is no project %q", project)
		}
		dir = h.clone(project)
		if _, err := os.Stat(dir); err != nil {
			return errors.New("it isn't cloned yet")
		}
	}
	return h.askAdapter(ctx, h.People, dir, question, answer)
}
