---
title: Agent-first CI and merge queue
description: A self-hosted Git merge queue for coding agents. Check parallel changes together before they reach main and reuse tests whose inputs still match.
hide: [navigation, toc]
---

<div class="intro" markdown>
<div markdown>

<span class="kicker">Self-hosted CI and merge queue for Git</span>

# Each branch passes. <br><span>Will the merge?</span>

Your coding agents work in parallel. As soon as one branch lands, the others have to work with code they haven't tested. Rerunning every check for every merge slows the queue.

TRIB tests their changes together on the latest `main`, reuses checks whose inputs still match and lands what passes.

[See how two passing branches can break checkout →](why.md)

[Try it locally →](quickstart.md){ .md-button .md-button--primary data-umami-event="quickstart" }
[Adopt TRIB →](adopt.md){ .md-button data-umami-event="adopt" }

```sh
go install github.com/getstackit/trib@main
```

</div>
<div class="compare" markdown>

<p class="scene">One agent changes the web app, one the API and one the mobile app. All four checks pass on each branch. How many more runs do you need?</p>
<div class="way usual">
<p><strong>12</strong> check runs<br><span>If you merge one at a time and rerun all four checks</span></p>
<table class="runs">
  <tr><td></td><th scope="col">Web</th><th scope="col">API</th><th scope="col">Mobile</th><th scope="col">Checkout</th></tr>
  <tr><th scope="row">Agent 1</th><td class="run">run</td><td class="run">run</td><td class="run">run</td><td class="run">run</td></tr>
  <tr><th scope="row">Agent 2</th><td class="run">run</td><td class="run">run</td><td class="run">run</td><td class="run">run</td></tr>
  <tr><th scope="row">Agent 3</th><td class="run">run</td><td class="run">run</td><td class="run">run</td><td class="run">run</td></tr>
</table>
</div>
<div class="way trib">
<p><strong>1</strong> check run<br><span>TRIB checks all three changes together</span></p>
<table class="runs">
  <tr><td></td><th scope="col">Web</th><th scope="col">API</th><th scope="col">Mobile</th><th scope="col">Checkout</th></tr>
  <tr><th scope="row">All three</th><td class="reused">✓ reused</td><td class="reused">✓ reused</td><td class="reused">✓ reused</td><td class="run">run</td></tr>
</table>
</div>

<div class="how" markdown>
Web, API and mobile each [name the files they need](checks.md#checking-only-what-a-change-affects). Only checkout tests a combination of files that no agent has checked yet.
</div>

</div>
</div>

<section class="show" markdown>
<div markdown>

## Hand over a branch and move on

With `trib commit` the agent saves its check results in Git. After `trib land` it can start the next task. If a branch comes back, `trib explain` shows the failure and how to reproduce it.

Run `trib agent install` for Claude Code or Codex on your machine. Use `trib init` to share the [skill](agents.md)
with your team, including people using Gemini CLI or GitHub Copilot.

[Coding agents →](agents.md)

</div>
<div class="terminal session" markdown>

```console
$ trib commit -m "Remove the unused stock field"
  pass  web          run 1ms
  pass  api          run 1ms
  pass  checkout     run 21ms

$ trib land
handed over stock-api, to land on main

$ trib explain -only stock-api
  checkout failed once merged with main
  to reproduce it:
    git fetch origin
    git switch stock-api
    git merge origin/main
    python3 checkout.py
```

</div>
</section>

<section class="wide" markdown>

## You see what needs you

What your agents have in progress, queued, landing and live is on one page. **Needs you** has the reviews that hold up the most work, what failed, and what is ready to promote.

[![The TRIB dashboard: work flows down a river from in progress to production. “Needs you” asks for a review that two more changes wait for.](assets/demos/dashboard.png)](assets/demos/dashboard.png)

</section>

<section class="show" markdown>
<div markdown>

## Keep unrelated work moving

If branches fail together, TRIB tries smaller groups and lands what passes. The branch that failed comes back with the output, so its agent can fix it.

[Recover from failures →](recovery.md)

</div>

[![A branch that was handed back, with the failed test and its output. Another one conflicts with main.](assets/demos/failure.png)](assets/demos/failure.png)

</section>

<section class="show" markdown>
<div markdown>

## Know what a release changes

Before you promote, see each change, how it was checked and what is worth a look. TRIB remembers what ran in production and when.

[How releases work →](releasing.md)

</div>

[![The preview of a promotion to production, with five changes and two things worth a look](assets/demos/promotion.png)](assets/demos/promotion.png)

</section>

<section class="show" markdown>
<div markdown>

## Start with one check

You need Git and one command that tests your project. No server, account or remote. People and agents use the same commands.

[Your first verified commit →](quickstart.md){ data-umami-event="quickstart" }

</div>
<div class="terminal" markdown>

=== "Commit"

    <video controls muted playsinline preload="none" width="954" height="532" aria-label="Stage greeting.txt and commit it after the greeting check passes." poster="assets/demos/commit.png" src="assets/demos/commit.mp4"></video>

    Stage greeting.txt and commit it after the greeting check passes.

=== "Verify"

    <video controls muted playsinline preload="none" width="954" height="532" aria-label="Verify main using the evidence from the commit, then inspect the confidence tag." poster="assets/demos/verify.png" src="assets/demos/verify.mp4"></video>

    Verify main using the evidence from the commit, then inspect the confidence tag.

=== "Fix a failure"

    <video controls muted playsinline preload="none" width="954" height="532" aria-label="A clean check rejects goodbye. Replace it with hello, stage the fix and commit again." poster="assets/demos/repair.png" src="assets/demos/repair.mp4"></video>

    A clean check rejects goodbye. Replace it with hello, stage the fix and commit again.

</div>

</section>

<div class="topics" markdown>
<div markdown>

## [Checks and evidence →](checks.md)

Choose the files each check needs and learn when TRIB can reuse a pass after a rebase.

</div>
<div markdown>

## [Merge queue →](landing.md)

Run a watcher, land a stack of branches and require review for changes to sensitive files.

</div>
<div markdown>

## [Coding agents →](agents.md)

Install the agent skill and use exit codes to decide when to retry, fix a check or wait.

</div>
<div markdown>

## [Releases →](releasing.md)

Follow a commit to staging and production, and deploy it with the tools you have.

</div>
<div markdown>

## [CLI reference →](cli.md)

Look up the commands and flags available on the main branch.

</div>
<div markdown>

## [Recover from failures →](recovery.md)

Find the commit that broke a check, reproduce the failure and get the fix onto main.

</div>
</div>
