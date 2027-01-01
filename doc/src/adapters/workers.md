# Workers

`trib watch -scale 1-4 -scale-with local` asks `trib-workers-local` for as many [workers](../monitoring.md#running-checks-on-other-machines)
as there is work for. Set this where `trib watch` runs:

```json
{"version": 1, "ask": "workers", "want": 3}
```

```json
{"have": 2, "why": "the third is still being built"}
```

- Start and stop only what it takes to get there, and answer right away. trib asks again every minute, so replace workers that died.
- Give the workers `TRIB_WORK_PASSWORD`, which the adapter gets.
- Say `"can_drain": true` if workers that you stop can finish their checks. Send them SIGTERM once. trib then also asks for fewer while checks run,
  and otherwise only after 5 idle minutes.

## On one machine

Set `TRIB_ADAPTER_LOCAL_WORKER` to the command for one worker. They keep running when `trib watch` stops. Their logs are
under `trib-workers` in the `.git` directory of the watcher's clone.

## With Railway

`trib-workers-railway` sets the number of replicas of the service named in `TRIB_ADAPTER_RAILWAY_WORKER`, with the same
`TRIB_ADAPTER_RAILWAY_TOKEN` as for [deployment](deploy.md). Use a dedicated worker service in one region. Resizing replaces all workers, so under
Settings, Deploy, set the draining time to at least the length of the slowest check. From 600 seconds on, the adapter says `can_drain`.

Use `-scale 0-4 -scale-with railway` to stop the whole worker deployment after five idle minutes. Leave the watcher running.
It starts the workers again when it has work. Allow for a cold start on the first check. Choose a minimum of one if it can't wait.

If you write one for Railway yourself, don't use `railway scale`. It deployed the newest commit of the branch in place of the pinned one.
