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
	Meta      struct{ CommitHash string }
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
		var held *adapter.Held
		for _, e := range all.Edges {
			d := e.Node
			if d.Meta.CommitHash == "" {
				continue
			}
			if d.Status == "SUCCESS" || d.Status == "SLEEPING" {
				if held != nil && held.Commit == d.Meta.CommitHash {
					held = nil
				}
				a.Services = append(a.Services, adapter.Service{Name: name, Commit: d.Meta.CommitHash, Held: held})
				break
			}
			// Railway does this if it doesn't know who pushed, such as an app.
			if d.Status == "NEEDS_APPROVAL" && held == nil {
				held = &adapter.Held{Commit: d.Meta.CommitHash, URL: link(at, name, d.ID)}
			}
		}
	}
	return a, nil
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
			var started struct{ ServiceInstanceDeployV2 string }
			if err := r.Ask(ctx, `mutation ($service: String!, $environment: String!, $commit: String!) {
				serviceInstanceDeployV2(serviceId: $service, environmentId: $environment, commitSha: $commit) }`, object{
				"service": at.Services[name], "environment": at.EnvironmentID, "commit": req.Commit}, &started); err != nil {
				return a, err
			}
			state, d = adapter.Deploying, deployment{ID: started.ServiceInstanceDeployV2, Status: "QUEUED"}
		}
		if state == adapter.Deployed {
			continue
		}
		a.State = state
		a.URL = link(at, name, d.ID)
		a.Why = fmt.Sprintf("%s is %s", name, strings.ToLower(strings.ReplaceAll(d.Status, "_", " ")))
		if state == adapter.Failed && i > 0 {
			a.Why += fmt.Sprintf(", but %s already runs %.8s", strings.Join(services[:i], " and "), req.Commit)
		}
		return a, nil
	}
	a.State = adapter.Deployed
	var pinned []string
	for _, name := range services {
		pinned = append(pinned, at.Services[name])
	}
	if err := r.pin(ctx, at.EnvironmentID, pinned, req.Commit); err != nil {
		// It runs, and that is what was asked for.
		a.Why = fmt.Sprintf("a change to its settings in Railway may bring back an older commit, because the one saved there couldn't be updated: %v", err)
	}
	return a, nil
}

type object = map[string]any

type stagedChanges struct {
	Status string
	Patch  object
}

// pin updates the commit that Railway has saved for services, without deploying anything.
// Deploying a commit doesn't do that, and Railway goes back to the saved one when somebody
// changes a setting. Services without one follow their branch, and are left alone.
func (r railway) pin(ctx context.Context, environment string, services []string, commit string) error {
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

// judge says how far a service has got with a commit, or nothing if somebody has to start
// that. The deployments are newest first.
func judge(all api.List[deployment], req adapter.DeployRequest) (state string, d deployment) {
	for i, e := range all.Edges {
		d = e.Node
		if i == 0 && d.Meta.CommitHash == "" && !d.CreatedAt.Before(req.Since) {
			return adapter.Deploying, d // it may well be this, and Railway doesn't say yet
		}
		if d.Meta.CommitHash != req.Commit || d.CreatedAt.Before(req.Since) {
			continue
		}
		switch d.Status {
		case "SUCCESS", "SLEEPING":
			return adapter.Deployed, d
		case "FAILED", "CRASHED", "REMOVED", "REMOVING", "SKIPPED":
			return adapter.Failed, d
		}
		return adapter.Deploying, d
	}
	// A previous request may already have started this rollout. Only
	// the newest deployment counts, and an old failure is retryable.
	if len(all.Edges) > 0 {
		if d = all.Edges[0].Node; d.Meta.CommitHash == req.Commit {
			switch d.Status {
			case "SUCCESS", "SLEEPING":
				return adapter.Deployed, d
			case "QUEUED", "BUILDING", "DEPLOYING":
				return adapter.Deploying, d
			}
		}
	}
	return "", deployment{}
}
