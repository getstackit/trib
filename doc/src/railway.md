# Run TRIB on Railway

This is for running TRIB on [Railway](https://railway.com), or having it deploy your project there. The images and their variables are in
[watching from a server](monitoring.md#watching-from-a-server).

## Services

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
