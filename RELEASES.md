# What to know before you update

## 0.3.0

**Homebrew installs the CLI and adapters together.** Run `brew install getstackit/tap/trib` on
macOS or Linux. If you installed with Go before, check which copy runs with `command -v trib`.

**Release from the dashboard.** A promotion can ask for a version before you confirm.
The GitHub release adapter can turn it into a stable tag, and a `promoted` hook can add
the changes to your release notes.

**trib moved to `github.com/getstackit/trib`.** Install it from there, such as with
`go install github.com/getstackit/trib@latest`. The images are now `ghcr.io/getstackit/trib` and
`ghcr.io/getstackit/trib-worker`. Those under `ghcr.io/jonnii` stay at 0.2.1, so change the
address in your Dockerfiles and services to update.

**Evidence only counts in work that trib landed.** Commits that reached main without `trib land`,
such as a pull request merged on GitHub or a direct push, have their checks run again. Otherwise a
stranger could claim in a commit message that a check passed. If only people you trust can get
something into main, `evidence: anyone` in `trib.yaml` brings back what it did before. See
[Evidence](https://github.com/getstackit/trib#evidence).

**trib now deletes branches that landed.** An hour after `trib watch -land` lands work, it deletes
the branch on the remote. That is on by default, and the first time it also goes for branches
that landed before you updated. Main keeps all of their commits.

Run `trib cleanup -dry-run` with the new version first. It shows what would go and deletes
nothing. To keep the branches, put
`cleanup: never` in `trib.yaml` before you update, together with `optional: [cleanup]`, because
the version that you run now doesn't know that setting. `cleanup: 7d` keeps them for a week. See
[Branches that landed](https://github.com/getstackit/trib#branches-that-landed).
