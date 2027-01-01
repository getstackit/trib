// Command trib-workers-railway has Railway run as many replicas of a service as trib wants
// workers.
//
// It needs a project token for one environment, in TRIB_ADAPTER_RAILWAY_TOKEN, and the name of
// the service that runs `trib work`, in TRIB_ADAPTER_RAILWAY_WORKER.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	api "github.com/getstackit/trib/adapters/internal/railway"
)

const serviceVariable = adapter.PrivatePrefix + "RAILWAY_WORKER"

func main() {
	adapter.Workers(func(ctx context.Context, req adapter.WorkersRequest) (adapter.WorkersAnswer, error) {
		r, service := railway{api.New(), 5 * time.Second}, os.Getenv(serviceVariable)
		if r.Token == "" || service == "" {
			return adapter.WorkersAnswer{}, fmt.Errorf("set %s to a project token of Railway, and %s to the service that runs trib work", api.TokenVariable, serviceVariable)
		}
		return r.workers(ctx, req.Want, service)
	})
}

type railway struct {
	api.Client
	settle time.Duration // how long Railway gets to act on a change
}

type object = map[string]any

// workers changes the number of replicas, if it has to. It doesn't commit a change to the
// environment, although Railway's own tool does, because Railway then deploys the newest commit
// of the branch, even for a service that is pinned to another one. Here, the last deployment
// starts again with another number of replicas. The old ones get as long as the service's
// draining time to finish what they run.
func (r railway) workers(ctx context.Context, want int, service string) (a adapter.WorkersAnswer, err error) {
	at, err := r.Place(ctx)
	if err != nil {
		return a, err
	}
	id := at.Services[service]
	if id == "" {
		return a, fmt.Errorf("%s has no service called %q", at.Environment, service)
	}
	deploy, err := r.config(ctx, at, id)
	if err != nil {
		return a, err
	}
	region, configured := "", 0
	// Resizing replaces even the busy replicas. Only opt in with at least
	// the ten-minute grace period recommended for workers.
	a.CanDrain = deploy.DrainingSeconds >= 600
	for name, there := range deploy.MultiRegionConfig {
		if there == nil {
			continue
		}
		if region != "" {
			return a, fmt.Errorf("%s runs in several regions, and it isn't clear in which one there should be more or fewer", service)
		}
		region, configured = name, there.NumReplicas
	}
	if region == "" {
		return a, fmt.Errorf("no region reported by Railway for %s", service)
	}
	if want < 0 {
		return a, errors.New("the worker count cannot be negative")
	}
	before, err := r.last(ctx, at, id)
	if err != nil {
		return a, err
	}
	if before.ID == "" {
		return a, fmt.Errorf("%s was never deployed", service)
	}
	a.Have = before.replicas(region)
	if before.Status != "SUCCESS" {
		a.Why = fmt.Sprintf("the last deployment of %s is %s, so its number stays", service, strings.ToLower(before.Status))
		return a, nil
	}
	if a.Have <= 0 {
		return a, fmt.Errorf("no replica count in the deployment of %s in %s", service, region)
	}
	// Railway requires a positive replica count. A stopped deployment keeps
	// both SUCCESS and its old count, so use the separate flag on every poll.
	// Changing size already starts a deployment with the requested count.
	if want == 0 || (want == configured && want == a.Have) {
		if before.DeploymentStopped {
			a.Have = 0
		}
		if want != a.Have {
			if err := r.setStopped(ctx, before.ID, want == 0); err != nil {
				return a, err
			}
			a.Have = want
		}
		return a, nil
	}
	if want != configured {
		var changed struct{ ServiceInstanceUpdate bool }
		if err := r.Ask(ctx, `mutation ($service: String!, $environment: String!, $input: ServiceInstanceUpdateInput!) {
			serviceInstanceUpdate(serviceId: $service, environmentId: $environment, input: $input) }`, object{
			"service": id, "environment": at.EnvironmentID,
			"input": object{"multiRegionConfig": object{region: object{"numReplicas": want}}}}, &changed); err != nil {
			return a, err
		}
		if !changed.ServiceInstanceUpdate {
			return a, errors.New("no confirmation from Railway that it changed the number")
		}
	}
	// Railway may start the deployment again by itself.
	select {
	case <-time.After(r.settle):
	case <-ctx.Done():
		return a, ctx.Err()
	}
	// If a resize was interrupted, the snapshot above still has the old
	// count. Leave the setting in place on errors so another poll can resume.
	latest, err := r.config(ctx, at, id)
	if err != nil {
		return a, err
	}
	for name, there := range latest.MultiRegionConfig {
		if there != nil && (name != region || there.NumReplicas != want) {
			return a, fmt.Errorf("the replica setting for %s changed while resizing it", service)
		}
	}
	if latest.MultiRegionConfig[region] == nil {
		return a, fmt.Errorf("the replica setting for %s disappeared while resizing it", service)
	}

	after, err := r.last(ctx, at, id)
	if err != nil {
		return a, err
	}
	if after.ID == "" {
		return a, fmt.Errorf("no deployment reported by Railway for %s after updating its replica count", service)
	}
	if n := after.replicas(region); after.ID != before.ID || after.Status != "SUCCESS" || n == want {
		a.Have = n
		if n != want {
			a.Why = fmt.Sprintf("waiting for Railway to deploy %s with %d replicas", service, want)
		}
		return a, nil
	}

	var started struct{ ServiceInstanceRedeploy bool }
	if err := r.Ask(ctx, `mutation ($service: String!, $environment: String!) {
		serviceInstanceRedeploy(serviceId: $service, environmentId: $environment) }`,
		object{"service": id, "environment": at.EnvironmentID}, &started); err != nil {
		return a, err
	}
	if !started.ServiceInstanceRedeploy {
		return a, errors.New("no confirmation from Railway that it redeployed the worker service")
	}
	a.Have = want
	return a, nil
}

// Target the deployment we inspected, even if a promotion has started since.
func (r railway) setStopped(ctx context.Context, id string, stop bool) error {
	query := `mutation ($id: String!) { changed: deploymentRestart(id: $id) }`
	if stop {
		query = `mutation ($id: String!) { changed: deploymentStop(id: $id) }`
	}
	var result struct{ Changed bool }
	if err := r.Ask(ctx, query, object{"id": id}, &result); err != nil {
		return err
	}
	if !result.Changed {
		return errors.New("no confirmation from Railway that it changed the worker deployment's state")
	}
	return nil
}

type deployConfig struct {
	DrainingSeconds   int
	MultiRegionConfig map[string]*struct{ NumReplicas int }
	Region            string
	NumReplicas       *int
}

func (r railway) config(ctx context.Context, at api.Place, service string) (deployConfig, error) {
	var now struct {
		Environment struct {
			Config struct {
				Services map[string]struct{ Deploy deployConfig }
			}
		}
	}
	err := r.Ask(ctx, `query ($environment: String!) { environment(id: $environment) { config } }`,
		object{"environment": at.EnvironmentID}, &now)
	return now.Environment.Config.Services[service].Deploy, err
}

type deployment struct {
	ID, Status        string
	DeploymentStopped bool
	Meta              struct{ ServiceManifest struct{ Deploy deployConfig } }
}

// replicas reads the deployment's own snapshot, as the Railway CLI does.
// Older snapshots record a region and a single replica count.
func (d deployment) replicas(region string) int {
	switch d.Status {
	case "SUCCESS", "SLEEPING", "INITIALIZING", "WAITING", "QUEUED", "BUILDING", "DEPLOYING":
	default:
		return 0
	}
	config := d.Meta.ServiceManifest.Deploy
	if config.MultiRegionConfig == nil && config.Region == region {
		if config.NumReplicas == nil {
			return 1
		}
		return max(0, *config.NumReplicas)
	}
	count := 0
	for name, there := range config.MultiRegionConfig {
		if there != nil {
			if name != region {
				return 0
			}
			count = there.NumReplicas
		}
	}
	return max(0, count)
}

// last returns the newest deployment of a service, or nothing if there is none.
func (r railway) last(ctx context.Context, at api.Place, service string) (d deployment, err error) {
	var there struct{ Deployments api.List[deployment] }
	err = r.Ask(ctx, `query ($input: DeploymentListInput!) { deployments(input: $input, first: 1) {
		edges { node { id status deploymentStopped meta } } } }`, object{"input": object{
		"projectId": at.ProjectID, "environmentId": at.EnvironmentID, "serviceId": service}}, &there)
	if err == nil && len(there.Deployments.Edges) > 0 {
		d = there.Deployments.Edges[0].Node
	}
	return d, err
}
