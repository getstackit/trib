# Deployment

To put commits somewhere with [`trib promote`](../stages.md#promoting), name an adapter in the stage. `deploy: railway` runs
`trib-deploy-railway`.

```json
{"version": 1, "ask": "deploy", "stage": "production", "commit": "5db743e8…",
 "since": "2026-12-23T21:30:00Z"}
```

```json
{"state": "deploying", "why": "page is building", "url": "https://railway.com/project/…"}
```

- **Answer right away.** trib asks the same every few seconds until `state` is `deployed` or `failed`, for up to 30 minutes, or 5 if
  the adapter only fails.
- **Only start what isn't there or under way.** The next question may come from another process, because trib can be what is being
  deployed.
- **Ignore older failures.** A deployment of that commit that failed before `since` doesn't count.
- **`with`** has what the stage [asks for](../release-script.md#ask-for-a-version), such as `{"version": "v1.4.0"}`.
- **`jobs`** can list work that this started elsewhere, in every answer: its `worker` (the provider), `name` and `state` (`queued`, `running`,
  `passed`, `failed` or `skipped`), and if known its `step`, `url`, `started` and `ended`. They don't decide when the deployment is done.
- trib believes `deployed` once the stage's `environment` says the same.

It can also say what runs there. trib shows it if that isn't what was promoted:

```json
{"version": 1, "ask": "running", "stage": "production"}
```

```json
{"services": [{"name": "page", "commit": "5db743e8…"}, {"name": "watcher", "commit": "1f0aa9c2…", "held": {"commit": "9496ae46…", "url": "https://…"}}]}
```

`held` is the newest deployment that trib didn't start, if it waits there for a person's approval. With the adapter's name as `environment`, as
in `environment: github-release`, trib asks this instead of a URL. All services then have to run the same commit.

## With GitHub's releases

`trib-deploy-github-release` makes a tag and waits until a workflow of yours that runs for tags has made the release:

```yaml
stages:
  - name: published
    environment: github-release
    deploy: github-release
    asks: [version]
    checks: [installs]
```

- It uses the login of `trib-forge-github`, which needs write access to `contents`. With read access to `actions` too, it notices at once
  if the workflow fails.
- `version` looks like `v1.4.0` or `1.4.0`. After a failure, promote the same commit again with the same one.
- With `asks: [stable_version]`, a new version has to be newer than the latest release, the tag always begins with `v`, and the whole
  workflow has to finish. This needs read access to `actions`.

## With Railway

- `TRIB_ADAPTER_RAILWAY_TOKEN` is a project token for the environment with the stage's name. It can also change variables there.
- `TRIB_ADAPTER_RAILWAY_SERVICES` has the services in the order to deploy them, such as `page,watcher`. Put `trib watch` last.
- For a second environment, add the stage's name to both, in capitals and with `_` for `-`, as in `TRIB_ADAPTER_RAILWAY_TOKEN_STAGING`.
- Connect the services to the repository, and turn off deploying new commits by themselves.
- Don't leave changes staged in Railway. The adapter then can't save the promoted commit, and Railway may go back to an older one when
  somebody changes a setting.

## Updating the host

`trib host -update name` asks `trib-update-<name>` from the host directory. Set `TRIB_UPDATE_ENVIRONMENT` and `TRIB_UPDATE_SERVICE` to the environment and Host IDs when running outside the image. Return an empty `latest` when up to date.

```json
{"version": 1, "ask": "update", "current": "0.5.0"}
```

```json
{"latest":"0.5.1","notes":"https://example.org/releases/0.5.1","guide":"https://example.org/upgrade/0.5.1","can_apply":true}
```

Only change the installation if the request also includes `"apply":"0.5.1"`. Check that it still names the latest release
and that the installation still runs `current`. Return the same answer once the deployment is accepted.
