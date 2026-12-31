# Merging

Git finds a conflict wherever both sides changed the same lines. A tool that knows the language can settle some of those:

```yaml
adapters:
  merge: mergiraf
```

```json
{"version": 1, "ask": "merge", "files": [
  {"path": "api/user.go", "base": "…", "ours": "…", "theirs": "…"}]}
```

```json
{"files": [{"path": "api/user.go", "merged": "…"}]}
```

`ours` is what the target has. Leave out the files that you can't merge for certain, because no person looks at the result. If any is
missing, the work is handed back.

trib still hands back conflicts in these:

- files that one side deleted, renamed or added, and those that aren't text or are over 1 MB
- `trib.yaml`, and what [takes a person's approval](../landing.md#asking-for-a-persons-approval)
- files that no check sees before the work lands
- hotfixes

`trib conflicts` also shows conflicts that the tool would settle.

## With Mergiraf

Put [`mergiraf`](https://mergiraf.org) and `trib-merge-mergiraf` on the `PATH` of your
[workers](../monitoring.md#running-checks-on-other-machines), or of the machine that runs `trib watch -land` if you have none. The
`trib-worker` image lacks `mergiraf`, so [build your own](../monitoring.md#for-your-own-project) from it, or run
`cargo install --locked mergiraf`. Then try it there with `trib adapter check merge mergiraf`.
