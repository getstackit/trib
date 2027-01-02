// Command trib-deploy-railway has Railway run a commit, for trib promote.
//
// It needs a project token for one environment, in TRIB_ADAPTER_RAILWAY_TOKEN, which
// Railway makes under a project's settings. The environment has to have the name of the
// stage, so that nothing goes to the wrong one. TRIB_ADAPTER_RAILWAY_SERVICES has the names
// of the services to deploy, in order: each has to run the commit before the next one
// starts. If trib watch is one of them, put it last. For a second environment, the same two with
// the stage's name at the end, such as TRIB_ADAPTER_RAILWAY_TOKEN_STAGING.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	api "github.com/getstackit/trib/adapters/internal/railway"
)

// pinLimit keeps what comes after a deployment from holding up the news that it is done.
const pinLimit = 10 * time.Second

const (
	servicesVariable = adapter.PrivatePrefix + "RAILWAY_SERVICES"
)

func main() {
	adapter.DeployWithRunning(func(ctx context.Context, req adapter.DeployRequest) (adapter.DeployAnswer, error) {
		r, services, err := settings(req.Stage)
		if err != nil {
			return adapter.DeployAnswer{}, err
		}
		return r.deploy(ctx, req, services)
	}, func(ctx context.Context, req adapter.RunningRequest) (adapter.RunningAnswer, error) {
		r, services, err := settings(req.Stage)
		if err != nil {
			return adapter.RunningAnswer{}, err
		}
		return r.running(ctx, req, services)
	})
}

// settings are those of the stage, or the ones without a stage in their name. Token and services
// go together, so that one stage's token never meets another's services.
func settings(stage string) (r railway, services []string, err error) {
	r.Client = api.New()
	named := os.Getenv(servicesVariable)
	if token := os.Getenv(api.ForStage(api.TokenVariable, stage)); token != "" {
		r.Token, named = token, os.Getenv(api.ForStage(servicesVariable, stage))
	}
	services = strings.FieldsFunc(named, func(c rune) bool { return c == ',' || c == ' ' })
	if r.Token == "" || len(services) == 0 {
		return r, nil, fmt.Errorf("set %s to a project token of Railway, and %s to the services to deploy", api.TokenVariable, servicesVariable)
	}
	return r, services, nil
}

type railway struct{ api.Client }

type deployment struct {
	ID        string
	Status    string
	CreatedAt time.Time
	Meta      struct {
		CommitHash      string
		Reason          string
		VMScaleRedeploy bool
	}
}

// place says where the token is for, and makes sure that this is the stage and has the services.
func (r railway) place(ctx context.Context, stage string, services []string) (at api.Place, err error) {
	if at, err = r.Place(ctx); err != nil {
		return at, err
	}
	if !strings.EqualFold(at.Environment, stage) {
		return at, fmt.Errorf("the token is for the environment %q, not for %q", at.Environment, stage)
	}
	for _, name := range services {
		if at.Services[name] == "" { // before anything is deployed
			return at, fmt.Errorf("%s has no service called %q", at.Environment, name)
		}
	}
	return at, nil
}

// deployments returns the last ones of a service, newest first.
func (r railway) deployments(ctx context.Context, at api.Place, name string) (api.List[deployment], error) {
	var there struct{ Deployments api.List[deployment] }
	err := r.Ask(ctx, `query ($input: DeploymentListInput!) { deployments(input: $input, first: 20) {
		edges { node { id status createdAt meta } } } }`, object{"input": object{
		"projectId": at.ProjectID, "environmentId": at.EnvironmentID, "serviceId": at.Services[name]}}, &there)
	if err == nil && there.Deployments.Edges == nil {
		err = fmt.Errorf("no deployment history reported by Railway for %s", name)
	}
	return there.Deployments, err
}

// running says which commit each service runs. One that was never deployed is left out.
func (r railway) running(ctx context.Context, req adapter.RunningRequest, services []string) (a adapter.RunningAnswer, err error) {
	at, err := r.place(ctx, req.Stage, services)
	if err != nil {
		return a, err
	}
	for _, name := range services {
		all, err := r.deployments(ctx, at, name)
		if err != nil {
			return a, err
		}
		if len(all.Edges) == 0 {
			continue
		}
		d, held := current(all, at, name)
		if d.Meta.CommitHash == "" {
			return adapter.RunningAnswer{}, fmt.Errorf("cannot establish the running commit of %s", name)
		}
		a.Services = append(a.Services, adapter.Service{Name: name, Commit: d.Meta.CommitHash, Held: held})
	}
	return a, nil
}

// current finds the currently serving deployment, ignoring attempts that
// never came online. A crashed or completed replacement can have left an
// earlier deployment draining, so do not use an older success in that case.
func current(all api.List[deployment], at api.Place, name string) (deployment, *adapter.Held) {
	var held *adapter.Held
	for _, e := range all.Edges {
		d := e.Node
		switch d.Status {
		case "SUCCESS", "SLEEPING":
			if held != nil && held.Commit == d.Meta.CommitHash {
				held = nil
			}
			return d, held
		case "CRASHED", "COMPLETED":
			return deployment{}, nil
		case "NEEDS_APPROVAL": // Railway can hold a push from a GitHub App.
			if d.Meta.CommitHash != "" && held == nil {
				held = &adapter.Held{Commit: d.Meta.CommitHash, URL: link(at, name, d.ID)}
			}
		}
	}
	return deployment{}, nil
}

// link is where a person sees a deployment.
func link(at api.Place, service, id string) string {
	return fmt.Sprintf("https://railway.com/project/%s/service/%s?environmentId=%s&id=%s", at.ProjectID, at.Services[service], at.EnvironmentID, id)
}

func (r railway) deploy(ctx context.Context, req adapter.DeployRequest, services []string) (a adapter.DeployAnswer, err error) {
	at, err := r.place(ctx, req.Stage, services)
	if err != nil {
		return a, err
	}
	for i, name := range services {
		all, err := r.deployments(ctx, at, name)
		if err != nil {
			return a, err
		}
		state, d := judge(all, req)
		if state == "" {
			if err := r.verify(ctx, at, req, services[:i]); err != nil {
				return a, err
			}
			var started struct{ ServiceInstanceDeployV2 string }
			if err := r.Ask(ctx, `mutation ($service: String!, $environment: String!, $commit: String!) {
				serviceInstanceDeployV2(serviceId: $service, environmentId: $environment, commitSha: $commit) }`, object{
				"service": at.Services[name], "environment": at.EnvironmentID, "commit": req.Commit}, &started); err != nil {
				return a, err
			}
			if started.ServiceInstanceDeployV2 == "" {
				return a, fmt.Errorf("no confirmation from Railway that it started deploying %s", name)
			}
			state, d = adapter.Deploying, deployment{ID: started.ServiceInstanceDeployV2, Status: "QUEUED"}
		}
		if state == adapter.Deployed {
			continue
		}
		a.State = state
		a.URL = link(at, name, d.ID)
		a.Why = fmt.Sprintf("%s is %s", name, strings.ToLower(strings.ReplaceAll(d.Status, "_", " ")))
		if state == adapter.Failed {
			conflict := d.Meta.CommitHash != "" && d.Meta.CommitHash != req.Commit
			if conflict {
				if d.Status == "SUCCESS" && d.Meta.Reason == "redeploy" {
					a.Why = name + " was redeployed"
				}
				a.Why += fmt.Sprintf(" on %.8s, which conflicts with promotion of %.8s", d.Meta.CommitHash, req.Commit)
			}
			if i > 0 {
				a.Why += fmt.Sprintf(", but %.8s is already running on %s", req.Commit, strings.Join(services[:i], " and "))
			}
			if conflict {
				a.Why += ". Check Railway activity before retrying the promotion"
			}
		}
		return a, nil
	}
	if err := r.verify(ctx, at, req, services); err != nil {
		return a, err
	}
	var pinned []string
	for _, name := range services {
		pinned = append(pinned, at.Services[name])
	}
	var verificationErr error
	err = r.pin(ctx, at.EnvironmentID, pinned, req.Commit, func(ctx context.Context) error {
		verificationErr = r.verify(ctx, at, req, services)
		return verificationErr
	})
	if verificationErr != nil {
		return a, verificationErr
	}
	a.State = adapter.Deployed
	if err != nil {
		// It runs, and that is what was asked for.
		a.Why = fmt.Sprintf("a change to its settings in Railway may bring back an older commit, because the one saved there couldn't be updated: %v", err)
	}
	return a, nil
}

// verify checks the services again before a deployment or pin can depend on
// their earlier status. An independent Railway rollout may have superseded it.
func (r railway) verify(ctx context.Context, at api.Place, req adapter.DeployRequest, services []string) error {
	for _, name := range services {
		all, err := r.deployments(ctx, at, name)
		if err != nil {
			return err
		}
		if state, d := judge(all, req); state != adapter.Deployed {
			return fmt.Errorf("%s no longer has %.8s ready for promotion (Railway status %q, commit %.8q)", name, req.Commit, d.Status, d.Meta.CommitHash)
		}
	}
	return nil
}

type object = map[string]any

type stagedChanges struct {
	Status string
	Patch  object
}

// pin updates the commit that Railway has saved for services, without deploying anything.
// Deploying a commit doesn't do that, and Railway goes back to the saved one when somebody
// changes a setting. Services without one follow their branch, and are left alone.
func (r railway) pin(ctx context.Context, environment string, services []string, commit string, verify func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, pinLimit)
	defer cancel()
	var now struct {
		Environment struct {
			Config struct {
				Services map[string]struct{ Source struct{ CommitSha string } }
			}
		}
		EnvironmentStagedChanges *stagedChanges
	}
	if err := r.Ask(ctx, `query ($environment: String!) { environment(id: $environment) { config }
		environmentStagedChanges(environmentId: $environment) { status patch } }`, object{"environment": environment}, &now); err != nil {
		return err
	}
	change := object{}
	for _, id := range services {
		if saved := now.Environment.Config.Services[id].Source.CommitSha; saved != "" && saved != commit {
			change[id] = object{"source": object{"commitSha": commit}}
		}
	}
	if len(change) == 0 {
		return nil
	}
	// Railway only applies everything that is staged, and that can be somebody's unfinished work.
	if staged := now.EnvironmentStagedChanges; staged != nil && staged.Status != "COMMITTED" && !canStage(staged.Patch, change) {
		return errors.New("other changes are staged there")
	}
	var stage struct{ EnvironmentStageChanges struct{ Patch object } }
	if err := r.Ask(ctx, `mutation ($environment: String!, $input: EnvironmentConfig!) {
		environmentStageChanges(environmentId: $environment, input: $input, merge: true) { patch } }`,
		object{"environment": environment, "input": object{"services": change}}, &stage); err != nil {
		return err
	}
	if !only(stage.EnvironmentStageChanges.Patch, change) {
		return errors.New("the patch returned by Railway differs from the requested commits, possibly because somebody staged changes at the same time")
	}
	if verify != nil {
		if err := verify(ctx); err != nil {
			return err
		}
	}
	// A second writer may have edited the environment since the merge.
	// The commit below applies the whole environment without a version check.
	var latest struct{ EnvironmentStagedChanges stagedChanges }
	if err := r.Ask(ctx, `query ($environment: String!) {
		environmentStagedChanges(environmentId: $environment) { status patch } }`, object{"environment": environment}, &latest); err != nil {
		return err
	}
	if staged := latest.EnvironmentStagedChanges; staged.Status == "" || staged.Status == "COMMITTED" || !only(staged.Patch, change) {
		return errors.New("staged changes no longer match the requested commits")
	}
	var applied struct{ EnvironmentPatchCommitStaged string }
	return r.Ask(ctx, `mutation ($environment: String!, $message: String) {
		environmentPatchCommitStaged(environmentId: $environment, commitMessage: $message, skipDeploys: true) }`,
		object{"environment": environment, "message": fmt.Sprintf("trib promoted %.8s", commit)}, &applied)
}

// canStage allows a previous attempt to have left a pin on some of the
// services we are about to update. Its commit may differ from this one.
func canStage(patch, change object) bool {
	pins, ok := stagedPins(patch)
	if !ok {
		return false
	}
	for id := range pins {
		if change[id] == nil {
			return false
		}
	}
	return true
}

// only requires every requested pin with its exact value before committing.
func only(patch, change object) bool {
	pins, ok := stagedPins(patch)
	return ok && reflect.DeepEqual(pins, change)
}

// stagedPins ignores empty sections of the patch. A source must contain
// exactly one commit pin. Nulls, even deep in the patch, remove settings.
func stagedPins(patch object) (object, bool) {
	if patch == nil {
		return nil, false
	}
	pins := object{}
	for key, value := range patch {
		if key != "services" && !empty(value) {
			return nil, false
		}
	}
	services, ok := patch["services"].(object)
	if !ok {
		_, present := patch["services"]
		return pins, !present
	}
	for id, value := range services {
		service, ok := value.(object)
		if !ok {
			return nil, false
		}
		for key, value := range service {
			if key != "source" {
				if !empty(value) {
					return nil, false
				}
				continue
			}
			source, _ := value.(object)
			sha, _ := source["commitSha"].(string)
			if len(source) != 1 || strings.TrimSpace(sha) == "" {
				return nil, false
			}
			pins[id] = object{"source": source}
		}
	}
	return pins, true
}

// empty says whether part of a patch changes nothing. Null does, because it takes things away.
func empty(value any) bool {
	o, ok := value.(object)
	for _, v := range o {
		ok = ok && empty(v)
	}
	return ok
}

// onlyResized follows consecutive Railway scale events back to the deployment
// before the promotion. A resize can hide a competing rollout of the same SHA.
// Missing history or an unknown revision cannot establish continuity.
func onlyResized(all api.List[deployment], hash string, req adapter.DeployRequest) bool {
	if hash == "" {
		return false
	}
	seenResize := false
	for _, e := range all.Edges {
		d := e.Node
		// A failed or skipped attempt for another revision never replaced
		// the running worker. It cannot establish continuity either.
		if (d.Status == "FAILED" || d.Status == "SKIPPED") && d.Meta.CommitHash != "" && d.Meta.CommitHash != req.Commit {
			continue
		}
		if d.Meta.CommitHash != hash || d.CreatedAt.IsZero() {
			return false
		}
		if seenResize {
			switch d.Status {
			case "SUCCESS", "SLEEPING", "REMOVING", "REMOVED":
				if d.CreatedAt.Before(req.Since) {
					return true
				}
			default:
				return false
			}
		}
		if !d.Meta.VMScaleRedeploy || d.Meta.Reason != "redeploy" {
			return false
		}
		seenResize = true
	}
	return false
}

// judge considers the newest decisive deployment first. Older successes
// cannot supersede a new rollout, and failures from before the request can be retried.
func judge(all api.List[deployment], req adapter.DeployRequest) (string, deployment) {
	for _, e := range all.Edges {
		d := e.Node
		hash := d.Meta.CommitHash
		// An absent timestamp cannot show that a rollout predates the request.
		recent := d.CreatedAt.IsZero() || !d.CreatedAt.Before(req.Since)
		switch d.Status {
		case "SUCCESS", "SLEEPING":
			if hash == req.Commit && hash != "" {
				return adapter.Deployed, d
			}
			if recent && !onlyResized(all, hash, req) {
				return adapter.Failed, d
			}
			return "", d
		case "CRASHED", "COMPLETED":
			if recent {
				return adapter.Failed, d
			}
			return "", d
		case "FAILED", "REMOVED", "REMOVING", "SKIPPED":
			if hash == req.Commit && recent {
				return adapter.Failed, d
			}
		case "NEEDS_APPROVAL":
			if hash == req.Commit && recent {
				return adapter.Deploying, d
			}
		default:
			// Unknown states and builds without a commit are treated as pending.
			if hash != "" && hash != req.Commit && !onlyResized(all, hash, req) {
				return adapter.Failed, d
			}
			return adapter.Deploying, d
		}
	}
	return "", deployment{}
}
