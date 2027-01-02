# Run TRIB on Railway

Use a new [Railway](https://railway.com) project for TRIB. Anyone with the dashboard password can manage all its repositories.
Checks run code from the repository. Only put projects whose contributors trust each other on the same workers.
[Who TRIB trusts](https://github.com/getstackit/trib/blob/main/SECURITY.md) explains what push access allows.

## Deploy a release

[Deploy on Railway →](https://railway.com/deploy/trib){ .md-button .md-button--primary }

Choose **Deploy** and keep the generated variables. The template pins both services to the same
TRIB release. **Host** has a public HTTPS address, a volume at `/data` and a generated password.
**Worker** connects over Railway's private network and picks up each repository you add.
Leave Host at one replica. To cap resource use after deployment, open each service in your Railway project
and choose [Settings → Deploy → Replica Limits](https://docs.railway.com/pricing/cost-control#replica-limits).
Start with 1 vCPU and 1 GB for Host and 2 vCPUs and 4 GB for Worker. Each Worker replica runs one check
at a time. On older deployments set the Worker start command to `tini -s -- trib-start work -most 1`.
Raise `-most` only when the replica can fit concurrent builds with room for Git and TRIB.

### Stop idle workers

To [stop idle workers](adapters/workers.md#with-railway), set these variables on **Host** and redeploy it. Choose
`0-1` for a single worker or `0-4` for up to four. Use a project token for the environment that runs **Worker**.
Leave the token off Worker.

```sh
TRIB_SCALE=0-4
TRIB_ADAPTER_RAILWAY_WORKER=Worker
TRIB_ADAPTER_RAILWAY_TOKEN="your project token"
```

Set Worker's draining time to at least the length of your slowest check before allowing multiple replicas.

## Check a GitHub repository

1. Open Host's public domain. Use `trib` as the username and the value of `TRIB_PASSWORD` in Host's **Variables** as the password.
2. Under **Connect an account**, enter the organization name or leave it blank for a personal account.
   Choose **Connect**, continue to GitHub, create the app and install it on just the repositories you want.
3. Return to the dashboard, select a repository and choose **Add**. If it isn't listed, use **Choose which ones trib can see**.
4. Under **Set up**, choose **Try checks on a worker**. Run the sample first to check the connection. Then paste your
   proposed `trib.yaml` and run it. Only the first stage runs, on a copy of `main`. Leave out secrets and on-demand workers.
5. Once it passes, commit `trib.yaml` at the root of `main` through your usual review process. If your Host lacks the
   trial form, start with this file.

```yaml
checks:
  checkout: test -s trib.yaml
stages:
  - name: fast
    checks: [checkout]
```

Open the project and look for the passing **fast** stage. The app needs permission to write the `confidence/fast` tag.
If checks wait, look for the project name in Worker's logs. If the stage fails before the check starts, check whether
`mise.toml` requires extra tools.

Landing starts off. [Try your own checks](adopt.md#1-try-your-existing-checks) and
[review branch protection and cleanup](adopt.md#3-try-the-queue-on-one-branch) before choosing **Set up → Turn landing on**.

## Upgrade both services

Railway leaves existing projects on their pinned images when the template changes. **If you run 0.4.0 or 0.5.0,
upgrade manually.** Read the [release notes](https://github.com/getstackit/trib/releases) for settings to change.

Back up the Host volume first. It contains the GitHub App key, connections and project settings. Keep the volume, domain
and variables. Wait for active checks and landings to finish.

- **Manual upgrade**. Stage the same exact release number on both image sources and apply the changes together.
  When leaving 0.4.0, also set the [limits and Worker command](#deploy-a-release).
  Rebuild [custom workers](#add-tools-to-worker) for each release.
- **Dashboard upgrade**. On builds with the updater, opening **Projects** checks GitHub for a newer stable release
  at most once an hour. If your project contains only the stock Host and Worker, you can set `TRIB_UPDATE_TOKEN`
  on Host alone to a Railway project token for this environment and redeploy Host. Anyone with the Host password
  can then confirm an update of both images. Remove the token to disable this option.

Follow both deployments in Railway. Check that the repositories are still listed and a new commit passes.
To roll back, restore both previous image tags together.

## Add tools to Worker

The [stock worker](monitoring.md#for-your-own-project) reads `mise.toml`. For system packages, build from the same Worker tag
as Host. For example, to run PostgreSQL with PostGIS and Chromium tests, pass that number as the build argument `VERSION`
and your lockfile's Playwright version as `PLAYWRIGHT_VERSION`.

```dockerfile
ARG VERSION
FROM ghcr.io/getstackit/trib-worker:${VERSION}
ARG PLAYWRIGHT_VERSION
RUN apt-get update && apt-get install -y --no-install-recommends \
      postgresql-17 postgresql-17-postgis-3 nodejs npm \
    && npx --yes "playwright@${PLAYWRIGHT_VERSION}" install-deps chromium \
    && rm -rf /var/lib/apt/lists/* \
    && find / -xdev -type f -perm /6000 -exec chmod a-s {} +
ENV PATH="/usr/lib/postgresql/17/bin:${PATH}"
```

Publish that image and change only Worker's source. Keep the template's start command and variables. In your check, start a temporary
database and run `CREATE EXTENSION postgis` in it. After installing the project's dependencies run
[`npx playwright install chromium`](https://playwright.dev/docs/browsers) as the check user.
Rebuild when you upgrade TRIB or Playwright.

## Separate watcher and dashboard

If you need [separate services](monitoring.md#one-watcher-for-all-projects), use these commands instead.
The following setup enables landing.

| Service | Start command | Notes |
|---|---|---|
| `watcher` | `tini -- trib-start watch -land` | One, never more. It holds the login that pushes |
| `worker` | `tini -- trib-start work` | As many as you need. It holds no login |
| `page` | `tini -- trib-start serve` | The only one with a public address |

Turn off automatic deploys for all three, so that they only run what somebody promoted.

### Separate worker pools

On a separate watcher (`trib host -watch`), the worker password opens all projects by default.
To limit it, set `TRIB_WORK_POOLS` **on the watcher only**. Copy each `name=address` from
`TRIB_PROJECTS` into exactly one pool. The watcher refuses to start if a project has no match.
Public access to the page has no effect on worker access.

```json
[
  {"name":"public","checks_only":true,"projects":["one=https://github.com/you/one.git","two=https://github.com/you/two.git"]},
  {"name":"private","projects":["shop=https://github.com/you/shop.git"],"password":"REPLACE_ME"}
]
```

Leave out the password for exactly one pool. It keeps the watcher's `TRIB_WORK_PASSWORD`
and is the only pool that `TRIB_SCALE` manages. For each other pool, generate a different
password of at least 20 random characters. Store the JSON as a secret. Start a separate
worker service with its pool's password as `TRIB_WORK_PASSWORD` and at least one replica.
Keep its credentials, volumes and Depot separate. Restrict network access to what its checks need.

Set `checks_only` to `true` to keep deployment steps and checks that request secrets off a pool.
They fail immediately unless you direct them to a separate runner with [`runs_on`](monitoring.md#running-checks-on-other-machines).
For a single `trib watch` use `-worker-checks-only` with `-workers`. Keep credentials off these machines.

Upgrade the watcher before adding a private repository. Keep the allowlist in place on rollback.
An older watcher that ignores it would give the original workers access to every repository.
Remove private projects before rolling back to such a version.

## Give each environment a token of its own

A project token opens one environment. The watcher takes the one for production as `TRIB_ADAPTER_RAILWAY_TOKEN`. For a stage called
`staging`, make a second one there and set it as `TRIB_ADAPTER_RAILWAY_TOKEN_STAGING`, with the services in
`TRIB_ADAPTER_RAILWAY_SERVICES_STAGING`. [The adapter](adapters/deploy.md#with-railway) has the rest.

On the combined host set `TRIB_DEPLOYS` to the exact HTTPS repository address under **Set up**, including `.git` if present.
Only that repository’s watcher gets the tokens. For a separate watcher with several projects use the project name instead.
Leave the variable empty to withhold the tokens from every project.

## Let TRIB deploy what lands

Railway only deploys a push by itself if it knows who pushed. It doesn't know TRIB's GitHub App, so those deployments wait with the state
**Needs approval**. Have TRIB deploy the stage instead, and turn off Railway's automatic deploys for that service:

```yaml
stages:
  - name: staging
    environment: https://staging.example.com
    checks: [smoke]
    deploy: railway
    automatic: true   # deploys as soon as the stage before it passed
```

## Changing a variable

After you change a variable, Railway offers **Deploy**. That builds the newest commit on the branch, even if nobody promoted it.

- **To save without deploying,** hold Option, or Alt, while you click **Deploy**. The service gets the value with its next deployment.
- **To use it at once,** save it that way, and then choose **Redeploy** in the menu of the deployment that runs.

If it happened anyway, `trib status` says that a service runs a commit that nobody promoted. Promoting puts it right.

Wait for a promotion to finish before editing the environment or redeploying any service. **Redeploy** can restart
the previous commit on a service still waiting its turn. If TRIB reports a conflict, check Railway activity for an
intentional rollback. If the promoted commit is still wanted, promote it again. TRIB skips services already running it.

If TRIB warns that it couldn't save the promoted commit in Railway, review the staged changes before applying them.

## Changing the login

Keep the old key or token until one landing has gone through every stage with the new one. What follows a landing, such as a deployment to
staging, can depend on who pushed.

Then delete the old one on GitHub and on Railway, also among the environment's shared variables.

## Run a Depot

Run one [Depot](cli/services.md#trib-depot) with a directory of its own. Set `TRIB_DEPOT_PASSWORD`
to at least 20 random characters, different from the watcher password. In the image use
`tini -- trib-start depot` and mount a volume at `/data`. Leave at least 2 GiB above
`-size-gib` for uploads. Keep port 7339 private and check availability at `/health`.

On each worker set `TRIB_DEPOT=http://depot.railway.internal:7339` and the same
`TRIB_DEPOT_PASSWORD`. Give each worker pool a different work password.
For a shared filesystem use `TRIB_DEPOT=file:///mnt/depot` instead and give the
check user access. Use a directory per trust boundary and manage its size yourself.
[Choose the builds to share](checks.md#sharing-build-outputs).
