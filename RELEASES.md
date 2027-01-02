# What to know before you update

## 0.5.0

**Upgrade Railway projects in place.** From 0.4.0, back up Host’s `/data` volume and wait for checks and landings to finish.
Set both images to `0.5.0` and apply the changes together. Keep the existing volume, domain and variables.
Set the Worker command to `tini -s -- trib-start work -most 1`. Start with 1 vCPU and 1 GB for Host and 2 vCPUs and 4 GB for Worker.

For later releases, **Projects** links to the release notes and upgrade instructions. To let anyone with the dashboard password
update both stock images, [enable dashboard upgrades](https://github.com/getstackit/trib/blob/v0.5.0/doc/src/railway.md#upgrade-both-services)
with a project token on Host alone.

**Review worker parallelism.** The [Railway template](doc/src/railway.md#deploy-a-release) now runs one check per Worker.
Existing deployments keep their start command. On Linux, remove fixed build job counts from `with` to use
[quota-aware defaults](doc/src/cli/services.md#trib-work).

**Check whether your builds need Git LFS contents.** The worker image now leaves pointers in place by default.
[Configure LFS downloads](doc/src/monitoring.md#for-your-own-project) before updating workers that need those files.

**Review who has the Host password.** Anyone with it can [try a draft](doc/src/railway.md#check-a-github-repository)
on a connected worker, including running commands that have never been pushed to the repository.

## 0.3.0

**Homebrew installs the CLI and adapters together.** Run `brew install getstackit/tap/trib` on
macOS or Linux. If you installed with Go before, check which copy runs with `command -v trib`.

**Release from the dashboard.** A promotion can ask for a version before you confirm.
The GitHub release adapter can turn it into a stable tag, and a `promoted` hook can add
the changes to your release notes.

**trib moved to `github.com/getstackit/trib`.** Install it from there, such as with
`go install github.com/getstackit/trib@latest`. The images are now `ghcr.io/getstackit/trib` and
`ghcr.io/getstackit/trib-worker`. Update your Dockerfiles and services to use these addresses.

**Evidence only counts in work that trib landed.** Commits that reached main without `trib land`,
such as a pull request merged on GitHub or a direct push, have their checks run again. Otherwise a
stranger could claim in a commit message that a check passed. If only people you trust can get
something into main, `evidence: anyone` in `trib.yaml` brings back what it did before. See
[Evidence](https://getstackit.github.io/trib/checks/#evidence).

**trib now deletes branches that landed.** An hour after `trib watch -land` lands work, it deletes
the branch on the remote. That is on by default, and the first time it also goes for branches
that landed before you updated. Main keeps all of their commits.

Run `trib cleanup -dry-run` with the new version first. It shows what would go and deletes
nothing. To keep the branches, put
`cleanup: never` in `trib.yaml` before you update, together with `optional: [cleanup]`, because
the version that you run now doesn't know that setting. `cleanup: 7d` keeps them for a week. See
[Branches that landed](https://getstackit.github.io/trib/landing/#branches-that-landed).
