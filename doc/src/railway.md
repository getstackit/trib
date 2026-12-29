# Run TRIB on Railway

This is what to know when the watcher, its workers and the page run on
[Railway](https://railway.com), or when TRIB deploys your project there. The images and their
variables are in [watching from a server](monitoring.md#watching-from-a-server).

## Services

| Service | Start command | Notes |
|---|---|---|
| `watcher` | `tini -- trib-start watch -land` | One, never more. It holds the login that pushes |
| `worker` | `tini -- trib-start work` | As many as you need. It holds no login |
| `page` | `tini -- trib-start serve` | The only one with a public address |

Turn off automatic deploys for the watcher, the workers and the production page. They
should run what somebody promoted, not whatever landed last.

## Give each environment a token of its own

A Railway project token opens one environment. For production the watcher takes
`TRIB_ADAPTER_RAILWAY_TOKEN`. For a stage called `staging`, make a second token in that
environment and set `TRIB_ADAPTER_RAILWAY_TOKEN_STAGING`, and name its services in
`TRIB_ADAPTER_RAILWAY_SERVICES_STAGING`.

If the watcher has several projects in `TRIB_PROJECTS`, set `TRIB_DEPLOYS` to the name of the one that
these tokens are for. No project gets them otherwise.

## Railway can hold deploys after a landing

Railway deploys a push by itself only if it knows who pushed. TRIB lands work as a GitHub
App, which has no account on Railway, so those deployments wait with the state
**Needs approval**. The stage then stays behind, though its checks passed.

Let TRIB deploy the stage instead. Deployments that it starts with a token aren't held:

```yaml
stages:
  - name: staging
    environment: https://staging.example.com
    checks: [smoke]
    deploy: railway
    automatic: true   # deploys as soon as the stage before it passed
```

See [promoting](stages.md#promoting) for `automatic`. Then turn off Railway's own automatic deploys
for that service, or the held ones pile up.

## Saving a variable can deploy the newest commit

After you change a variable, Railway offers **Deploy**. That doesn't restart what runs now. It
builds the newest commit on the branch, even if nobody promoted it.

- To save without deploying, hold Option, or Alt, while you click **Deploy**. The service
  gets the new value with its next deployment.
- To use the new value at once, save it that way, and then choose **Redeploy** in the menu of
  the deployment that runs. That takes the same commit again.

`trib status` says when a service runs a commit that nobody promoted. Promoting puts it right.

## Saving the promoted commit

For a service pinned to a commit, TRIB updates the saved pin after the deployment
succeeds. It can replace an earlier pin for that service. If other settings are
staged or the returned pins differ from the ones requested, TRIB leaves the
changes unapplied and reports a warning. Check the staged changes before applying
them yourself.

Avoid editing the environment while TRIB saves the pins. TRIB reads back the
patch just before applying it, but another edit can still arrive between those
two requests.

## Changing the login

Keep the old key or token until one landing has gone through every stage with the new one. A
landing that works proves only that TRIB may push. What follows it, such as a deployment to
staging, can depend on who pushed.

Then delete the old one in both places: on GitHub, and the variable on Railway. Look at the
environment's shared variables too.

## Memory and CPU

Two CPUs and 2 GB are enough for a worker that runs two checks at a time, if each stays
below 1 GB. Railway stops a container that goes over its limit, and TRIB runs the check
again elsewhere. `trib status` and the page show how much memory each check used.

A new container starts without caches, so the first checks after a deployment are slow.
