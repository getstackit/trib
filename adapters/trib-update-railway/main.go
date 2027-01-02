// Command trib-update-railway checks for a TRIB release and can update both
// stock images with one patch to the host's own Railway environment.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"golang.org/x/mod/semver"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/railway"
)

const repo = "https://github.com/getstackit/trib"

func main() {
	adapter.Update(func(ctx context.Context, q adapter.UpdateRequest) (adapter.UpdateAnswer, error) {
		client := railway.New()
		client.Token = os.Getenv("TRIB_UPDATE_TOKEN")
		u := updater{client, os.Getenv("TRIB_UPDATE_ENVIRONMENT"), os.Getenv("TRIB_UPDATE_SERVICE")}
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		return u.update(ctx, q, "https://api.github.com/repos/getstackit/trib/releases/latest")
	})
}

type updater struct {
	api               railway.Client
	environment, host string
}

func stable(tag string) bool {
	return tag != "" && semver.Canonical(tag) == tag && semver.Prerelease(tag) == ""
}

func (u updater) update(ctx context.Context, q adapter.UpdateRequest, address string) (a adapter.UpdateAnswer, err error) {
	if !stable("v" + q.Current) {
		return a, errors.New("expected a released TRIB image")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return a, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return a, err
	}
	defer res.Body.Close()
	var release struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil || !stable(release.Tag) || release.Draft || release.Prerelease {
		return a, errors.New("could not verify the latest stable TRIB release")
	}
	if semver.Compare(release.Tag, "v"+q.Current) > 0 {
		a.Latest = release.Tag[1:]
		a.Notes = repo + "/releases/tag/" + release.Tag
		a.Guide = repo + "/blob/" + release.Tag + "/doc/src/railway.md#upgrade-both-services"
		a.CanApply = u.api.Token != "" && u.environment != "" && u.host != ""
	}
	if q.Apply == "" {
		return a, nil
	}
	if !a.CanApply || q.Apply != a.Latest {
		return a, errors.New("cannot apply that version")
	}
	return a, u.apply(ctx, q.Current, q.Apply)
}

type service struct {
	ServiceID, ServiceName string
	Source                 struct{ Image, Repo string }
}

func (u updater) apply(ctx context.Context, current, next string) error {
	var state struct {
		ProjectToken struct {
			EnvironmentID string
			Environment   struct{ ServiceInstances railway.List[service] }
		}
		EnvironmentStagedChanges *struct{ Status string }
	}
	if err := u.api.Ask(ctx, `query($id: String!) {
  projectToken { environmentId environment {
   serviceInstances(first: 100) { edges { node { serviceId serviceName source { image repo } } } }
  } }
  environmentStagedChanges(environmentId: $id) { status }
 }`, map[string]any{"id": u.environment}, &state); err != nil {
		return err
	}
	if state.ProjectToken.EnvironmentID != u.environment {
		return errors.New("wrong Railway environment")
	}
	if staged := state.EnvironmentStagedChanges; staged != nil && staged.Status != "COMMITTED" {
		return errors.New("finish the staged Railway changes first")
	}
	images := map[string]string{"Host": "ghcr.io/getstackit/trib:", "Worker": "ghcr.io/getstackit/trib-worker:"}
	services := map[string]any{}
	for _, edge := range state.ProjectToken.Environment.ServiceInstances.Edges {
		s := edge.Node
		image, ok := images[s.ServiceName]
		if !ok || s.ServiceID == "" || (s.ServiceName == "Host") != (s.ServiceID == u.host) || s.Source.Image != image+current || s.Source.Repo != "" {
			return errors.New("expected Host and Worker with matching stock TRIB images")
		}
		delete(images, s.ServiceName)
		services[s.ServiceID] = map[string]any{"source": map[string]string{"image": image + next}}
	}
	if len(images) != 0 {
		return errors.New("missing Host or Worker")
	}
	// Commit our own patch directly. Never commit the environment's staged edits.
	var saved struct{ EnvironmentPatchCommit string }
	if err := u.api.Ask(ctx, `mutation($id: String!, $patch: EnvironmentConfig!, $message: String!) {
  environmentPatchCommit(environmentId: $id, patch: $patch, commitMessage: $message, skipDeploys: false)
 }`, map[string]any{"id": u.environment, "patch": map[string]any{"services": services}, "message": "Update TRIB to " + next}, &saved); err != nil {
		return err
	}
	if saved.EnvironmentPatchCommit == "" {
		return errors.New("no update confirmation from Railway")
	}
	return nil
}
