package engine

import (
	"cmp"
	"context"
	"fmt"
)

func checkScope(name string) error {
	if name != "" && !validScope(name) {
		return fmt.Errorf("scope %q must be one printable word of at most 128 bytes without commas", name)
	}
	return nil
}

// scopeFor reads only the adapter selected by the target, never by submitted code.
func (t *Trib) scopeFor(ctx context.Context, target, ref, branch, scope string) (string, error) {
	if scope != "" {
		return scope, checkScope(scope)
	}
	config, err := t.repo.config(ref)
	if err != nil || config.Adapters.Stacks == "" {
		return "", nil
	}
	local, err := t.repo.localStacks(ctx, config.Adapters.Stacks, target, []string{branch})
	if err != nil {
		fmt.Fprintf(t.out, "couldn't read the scope of %s: %v. Use -scope to set it explicitly.\n", branch, err)
		return "", nil
	}
	scope = local[branch].Scope
	return scope, checkScope(scope)
}

func (t *Trib) coordinate(ctx context.Context, state *submissionState, s submission, request *marker, notice *announcement) error {
	target := string(state.target)
	markers, err := state.markers()
	if err != nil {
		return err
	}
	// Keep the metadata on a correction, including a fresh tip after handback.
	if request.id == "" {
		for _, old := range markers {
			if old.branch == request.branch && old.name == request.name {
				request.scope, request.after = old.scope, old.after
				break
			}
		}
	}
	scope := cmp.Or(s.Scope, request.scope)
	if notice != nil && !notice.dropped {
		scope = cmp.Or(scope, notice.scope)
	}
	requested := scope != ""
	scope, err = t.scopeFor(ctx, target, string(s.Base), request.branch, scope)
	if err != nil {
		return err
	}
	w, err := state.worker()
	if err != nil {
		return err
	}
	if scope != "" && !w.Supports(requestScopes) {
		if requested {
			return fmt.Errorf("the watcher for %s needs request-scopes support to record this scope", target)
		}
		fmt.Fprintln(t.out, "the watcher cannot record a scope yet, handing over without the adapter scope")
		scope = ""
	}
	request.scope = scope
	if s.After != "" || request.after != "" {
		if w.OnlyChecks || !w.Supports(requestOrder) {
			return fmt.Errorf("the watcher for %s needs request-order support before it can enforce -after", target)
		}
		if s.After != "" {
			request.after, err = t.repo.pinAfter(ctx, markers, request.branch, request.head, s.After, string(s.Base))
			if err != nil {
				return err
			}
		}
	}
	return nil
}
