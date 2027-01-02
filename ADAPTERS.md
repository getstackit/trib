# Adapters

Choose a setup guide to use an existing adapter. To write your own in any language, follow the contract for the task.

| Adapter contract | trib asks | Without an adapter | Setup guides |
|---|---|---|---|
| [Pack](doc/src/adapters/pack.md) | Which tool caches can a check share? | Runs with the tool’s defaults | Go, Node.js |
| <a id="graph"></a>[Graph](doc/src/adapters/graph.md) | Which files does each check depend on? | Previews omit graph advice | [Go][go] |
| <a id="stacks"></a><a id="restacking"></a><a id="landing-a-whole-stack"></a>[Stacks](doc/src/adapters/stacks.md) | What does each branch build on? | Uses commits or pull requests | [Stackit and GitHub][stacks] |
| <a id="forge"></a><a id="news-from-the-forge"></a><a id="showing-progress-on-the-forge"></a><a id="what-is-in-the-way"></a><a id="with-github"></a>[Forge](doc/src/adapters/forge.md) | Which pull requests are open and who approved them? | Anyone who can push can land | [GitHub][forge] |
| <a id="merging"></a>[Merging](doc/src/adapters/merge.md) | Can you resolve this conflict? | Hands the work back | [Mergiraf][mergiraf] |
| <a id="deployment"></a><a id="with-githubs-releases"></a><a id="with-railway"></a>[Deployment](doc/src/adapters/deploy.md) | Deploy this commit or report what runs there | Checks a URL and never deploys | [Railway][railway], [GitHub releases][releases] |
| [Host updates](doc/src/adapters/deploy.md#updating-the-host) | Is there a newer release of trib? | Leaves upgrades to the operator | [Railway](doc/src/railway.md#upgrade-both-services) |
| <a id="promotion-hooks"></a>[Promotion hooks](doc/src/adapters/promotion.md) | May this commit go to this environment? | Goes by its checks | [Write a hook][promotion] |
| <a id="workers"></a>[Workers](doc/src/adapters/workers.md) | Keep this many machines ready for checks | Uses the workers that connect | [Local][local], [Railway][railway-workers] |
| <a id="on-demand-workers"></a>[On-demand workers](doc/src/adapters/exec.md) | Run this check or step | Uses its workers | [GitHub Actions][actions] |
| <a id="secrets"></a><a id="github-app-tokens"></a>[Secrets](doc/src/adapters/secrets.md) | Fetch a credential for a check or step | Reads a variable on the machine | [GitHub Apps][app-tokens] |
| <a id="people"></a>[People](doc/src/adapters/people.md) | Who signed in and what can they do? | Asks for one password | [GitHub][sign-in] |
| <a id="connections"></a>[Connections](doc/src/adapters/connect.md) | Give `trib host` access to repositories | Requires manual setup | [GitHub][connect] |
| <a id="fixers"></a>[Fixers](doc/src/adapters/fix.md) | Start a repair for this request | Leaves repairs to the team | [Write a fixer][fixer] |

[go]: https://getstackit.github.io/trib/graph/#go-driver
[stacks]: https://getstackit.github.io/trib/adapters/stacks/#stackit-and-github
[forge]: https://getstackit.github.io/trib/adapters/forge/#with-github
[mergiraf]: https://getstackit.github.io/trib/adapters/merge/#with-mergiraf
[railway]: https://getstackit.github.io/trib/adapters/deploy/#with-railway
[releases]: https://getstackit.github.io/trib/adapters/deploy/#with-githubs-releases
[promotion]: https://getstackit.github.io/trib/adapters/promotion/
[local]: https://getstackit.github.io/trib/adapters/workers/#on-one-machine
[railway-workers]: https://getstackit.github.io/trib/adapters/workers/#with-railway
[actions]: https://getstackit.github.io/trib/monitoring/#running-checks-on-github-actions
[app-tokens]: https://getstackit.github.io/trib/adapters/secrets/#github-app-tokens
[sign-in]: https://getstackit.github.io/trib/monitoring/#signing-in-with-github
[connect]: https://getstackit.github.io/trib/monitoring/#several-projects
[fixer]: https://getstackit.github.io/trib/agents/#writing-a-fixer

To export [OpenTelemetry traces](doc/src/monitoring.md#tracing-landings), pipe events to `trib-traces-otlp`.
Use a [hook](doc/src/hooks.md) when main breaks or work comes back, or [a step](doc/src/release-script.md) to deploy by script.

## Installing one

```yaml
adapters:
  stacks: stackit
```

`trib watch -land` looks for `trib-stacks-stackit` on its `PATH`. The image includes the Railway, Stackit and GitHub adapters
except `trib-stacks-github`. To install another adapter from this repository, substitute its name in the command below.

```sh
go install github.com/getstackit/trib/adapters/trib-stacks-stackit@main
```

Pass secrets in `TRIB_ADAPTER_` variables. trib hides them from checks, but checks running as the same user could still find them.
Use `-check-user` too. [Secret providers](doc/src/adapters/secrets.md) take their own variables.

## Writing one

- **Input and output.** It gets one JSON object on standard input, prints one on standard output, and exits. It runs in a clone unless
  the contract says otherwise. [`adapter/`](https://github.com/getstackit/trib/tree/main/adapter) defines the fields and handles JSON in Go.
- **If it can't answer,** it says why on standard error and exits with another status than 0. trib shows that, goes on with the last
  answer, and asks again later. Only newer work that may need an [approval](doc/src/adapters/forge.md) waits.
- **Give lists even if they are empty.** `{"pulls": []}` says that there are none, and `{}` is no answer. Neither is a word that trib
  doesn't know in `says`, `state` or `kind`.
- **Ignore fields that you don't know.** Refuse another `version`, and any `ask` that you can't answer.
- **Keep stdout and stderr within 64 MiB each.** Exceeding either limit invalidates the answer. On cancellation or timeout,
  trib sends SIGTERM to the process group. Exit within one second, or 15 for [on-demand workers](doc/src/adapters/exec.md).
- **Be quick.** Work waits while trib asks, and it gives up after 30 seconds unless the adapter contract says otherwise.

Set the adapter's variables, then [check its responses](doc/src/cli/setup.md#trib-adapter-check). This checks the format
without deploying or starting anything.

```sh
trib adapter check forge github
```
