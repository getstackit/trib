# Promotion hooks

For each name under a stage's [promotion settings](../stages.md#release-candidates-by-channel), the watcher runs
`trib-hook-<name>`, or the [step](../releasing.md#ask-somebody-first) of that name:

```json
{"version":1,"event":"promotion","repo":"shop","branch":"main","stage":"production",
 "from":"1f0aa9c2…","commit":"5db743e8…","config":"abe52ce9…"}
```

`from` is what runs there, or empty if unknown, and `config` is the Git blob of `trib.yaml`. Go by these hashes, since the files that are
checked out may be of another commit. Store an approval by all of these fields, so that it doesn't count for anything else.

| Answer | If it is required |
|---|---|
| `{"passed":true,"reason":"QA approved"}` | the commit may go there |
| `{"passed":false,"reason":"Regression in backtest"}` | it may not |
| `{"pending":true,"reason":"Awaiting QA"}` | it waits, and trib asks again after at least 30 seconds |
| anything else, or none within 30 seconds | the same |

A bare `true` or `false` works too. Yes and no are final until another commit runs there or `trib.yaml` changes. Keep secrets out of `reason`,
which goes into Git. An approval never starts a deployment.
