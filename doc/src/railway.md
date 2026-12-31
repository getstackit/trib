# Run TRIB on Railway

Use a new [Railway](https://railway.com) project for TRIB. Anyone with the dashboard password can manage all its repositories.
Checks run code from the repository. Only put projects whose contributors trust each other on the same workers.
[Who TRIB trusts](https://github.com/getstackit/trib/blob/main/SECURITY.md) explains what push access allows.

## Deploy a release

**On 0.3.0**, use the [manual setup](#manual-setup-for-030). Automatic worker setup needs a release that includes
`deploy/railway/create`. The marketplace template is pending that release.

From a checkout of that [release tag](https://github.com/getstackit/trib/releases), with Node.js 22 or newer, npm and
the [Railway CLI](https://docs.railway.com/cli) signed in, run the following with your workspace name or ID.

```sh
deploy/railway/create "My Workspace"
```

This creates a billable project with two services from the same release. **Host** has a public HTTPS address, a volume
at `/data` and a generated password. **Worker** connects over Railway's private network. There are no keys to exchange.
Leave Host at one replica. Add Worker replicas for more capacity.

## Check a GitHub repository

1. Open Host's public domain. Use `trib` as the username and the value of `TRIB_PASSWORD` in Host's **Variables** as the password.
2. Under **Connect an account**, enter the organization name or leave it blank for a personal account.
   Choose **Connect**, continue to GitHub, create the app and install it on just the repositories you want.
3. Return to the dashboard, select a repository and choose **Add**. If it isn't listed, use **Choose which ones trib can see**.
4. Commit this `trib.yaml` at the root of `main` through your usual review process. If you have one already, use that.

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

### Manual setup for 0.3.0

Create **Host** from `ghcr.io/getstackit/trib:0.3.0`. Set the start command to `tini -- trib-start host`, mount a volume at
`/data`, set `PORT=8080` and give `TRIB_PASSWORD` at least 20 random characters. Generate a public domain for port 8080.

After adding the repository above, open **Set up**. Create **Worker** from `ghcr.io/getstackit/trib-worker:0.3.0`.
Copy the project's `TRIB_WORK_PASSWORD` and set `TRIB_WATCHER` to `http://host.railway.internal:8080/p/NAME`,
replacing `NAME` with the project's name. Give each repository its own Worker service on this release.

## Upgrade both services

Back up the Host volume first. It contains the GitHub App key, connections and project settings. Keep the volume, domain
and variables. Wait for active checks and landings to finish. Stage the same exact release number on both image sources
and apply the changes together. Check that the repositories are still listed and a new commit passes. To roll back,
restore both previous image tags together.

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

Publish that image and change only Worker's source. Keep its default start command. In your check, start a temporary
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

Two CPUs and 2 GB are enough for a worker that runs two checks at a time, if each stays below 1 GB. `trib status` shows how much each used.
Railway stops a container that goes over its limit.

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

Don't edit the environment while a promotion ends, because TRIB then saves the promoted commit there. If it warns that it couldn't, look at
the staged changes before you apply them.

## Changing the login

Keep the old key or token until one landing has gone through every stage with the new one. What follows a landing, such as a deployment to
staging, can depend on who pushed.

Then delete the old one on GitHub and on Railway, also among the environment's shared variables.
