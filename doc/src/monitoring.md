# Monitoring

Run `trib serve` and open [the dashboard](http://127.0.0.1:7337/).
In this sample repository, select **Queued** to see the four branches
that can share the next run of the checks.

[![Four branches in the merge queue](assets/demos/queue.png)](assets/demos/queue.png)

Select **main** to compare stages. Here `integration` is one commit behind
and `smoke` is three behind. Select a stage label to inspect its history.

[![Stage labels along the commit history](assets/demos/stages.png)](assets/demos/stages.png)


## Watching

Leave `trib watch` running on any machine that can push to origin. It looks for
new commits every 10 seconds, or as often as `-every` says. If several arrive
at once, it checks only the newest. It checks a failing commit once and then
waits for a newer one, so use `trib run` to try the same commit again. If the
network or a push fails, it keeps retrying without repeating checks that passed.

## Seeing what's happening

`trib serve` shows a branch on a page at http://127.0.0.1:7337. `trib status` prints how
far each stage has got, what is being checked now, and what broke, and `trib status
-json` has all that the page shows, for programs and agents.

Every part of the page is at http://127.0.0.1:7337/components/ too, drawn with made-up data, for
people who change how it looks.

The top of the page says how the branch is, with a dial for each thing that shows whether work
goes through as it should. The thick part of a dial is its normal range. If all are in it, there is
nothing to look at. One that isn't is orange, or red if it is by far, and the top says why and what to
do, if trib knows. The top itself is only red if something is broken, so that work can't go on until
somebody does something. A phone has short names for the dials:

- **Since queue moved:** nothing landed or was handed back for this long while work is in line.
  Normal is up to 15 minutes, or three times what the checks usually take if that is longer.
- **Time to land:** the median of the last hour, or of the work still in line if that waits longer.
  Normal is up to three times what the checks usually take: the run that is under way, the work's
  own, and one to spare.
- **Check duration:** the longest check of a run that landed, as the median of the last hour. Normal is
  up to one and a half times the usual, and at least a minute more than that.
  Behind it are the times of every check, those before landing and those after, and when each last
  ran, as evidence often stands in for a run. The dial only goes by
  the ones before.
- **Runs that landed:** of the last 10 runs in the last hour. Normal is 7 or more.
- **Newest version:** how long work has landed since a commit last passed all that comes before the
  first environment that waits for a person to promote it. Without one, it is the last environment. Normal is up to 30 minutes.

What the checks usually take is the time of the slowest one that work needs to land, by the landings
of the last seven days. trib needs three hours with landings to know it. Work that is held for an
approval or for other work doesn't count, and nothing is off just because nobody hands over work.
`trib status -json` has them as `dials`, and `trib status` starts with `STUCK` if nothing lands or no
new version gets ready for that long.

If `trib watch` hasn't been heard for three minutes, the page and `trib status` say that before
anything else.

You can say yourself how long landing should take at most:

```yaml
dials:
  time-to-land: 10m
```

Point at a dial, or go to it with the keyboard, and it says what it measures, what is normal, and if
it is off or near its limit, the likely cause and what to do. Pick it to see all likely causes, such
as checks that wait for a worker, runs that fail, or work that passed and waits for its turn. Each
has the next step, or says that there is none. `trib status -json` has these as the `causes` of a dial.

Below that is what is behind the dial: every landing of the last three days and what its time went on,
every run of each check and what evidence saved, which runs landed nothing, and when a stage was
broken.

Behind the check duration, each check says whether it got slower or faster. That compares its last ten
runs in landing with up to 40 before them. As times go up and down anyway, it only counts if the usual
time changed by a fifth or more and the new runs are clearly on that side. If most other checks
changed the same way at the same time, it says that the cause is probably the workers.

It also counts the work of each day that came without evidence, and lists the latest. That is work
whose last commit has no evidence, so nobody used `trib commit` for it and the checks it needed ran while
landing. Work that changes only what `ignore` lists doesn't count, and neither does a last commit that
does only that. It doesn't ask whether the evidence was still good when the work landed.

Behind "Since queue moved" is how many changes landed each day with a review, if the project uses an
[adapter for the forge](landing.md#asking-for-a-persons-approval). A review means that somebody other than whoever
opened the pull request approved it. Self-approved changes are counted apart. Work that landed before trib
recorded this is left out, and so is what trib reverts or puts back by itself.

If you didn't look at the page for half an hour, it says below the dials what happened while you were
away: how much landed and from how many agents, and what went wrong and was fixed.
"See all" lists it, by agent session. It goes once you have closed that list or hidden it, or after ten
minutes. The browser remembers when you last looked, so a phone and a laptop each have their own
absence. It goes back three days at most, or 600 landings.

Below that, the page lists what needs a person: pull requests to approve, commits left in
quarantine, and work that was handed back and that nobody touched for three hours. What holds
up the most other work comes first.

The river shows all work, with a dot for each piece, so that it still fits on a phone with
hundreds of them. The river is as wide as the work in it: first what nobody has handed over
yet, then what is queued, in groups that land on the
same run of the checks, and then what is being checked. Work that was handed back or that
waits for an approval sits at the side. So does work whose checks failed while trib makes sure that
nothing else is to blame, as "Set aside".

What people put first is purple, at the left end of the queue, and work that made way for it says so.
A branch whose pull request was closed isn't in the river any more, even if nobody deleted it.
It is listed under "Closed pull requests" until a new commit or reopening it brings it back.

A dot is hollow until its work is handed over, and comes in three sizes: up to 50 changed
lines, up to 400, and more. The ring around it shows how many of the checks that it needs to
land have passed: on its branch at first, and for real once it is being checked. There is no
ring if trib knows of none. Red with a cross means that a check failed or that it conflicts
with what has landed. A dashed one had nothing new for a day.

Joined dots are a stack: each builds on the next, also where they are in different stretches.
With more than a few of those, point at a dot or pick it to see the rest of its stack. The
lists show a stack as one, from its base up, and say what holds it up. Each stretch lists
only the work that it counts, and says where the rest of the stack is; pick that to see it.

Point at a dot to see its title, author and age. Its row lights up in the work list.
Point at a row or focus it with the keyboard to find its dot in the river. Pick a
stretch to list what is in it, or search for a title, an author or a folder to see where it
is. The time until work lands is an estimate from recent runs, and assumes that nothing
fails.

Press `/` to search and `Esc` to dismiss a selection. With the river in focus, use up and
down to move between stretches, then left and right to pick a dot and Enter to open it.
Opening a branch highlights its dependencies and the work that builds on it. Pick
**Follow branch** to keep its position above the river while you look at other work.
The link remembers the branch and shows where it landed while it is in the recent history.

**Landing** is the work that is checked together now. Pick it to see when all of it lands or
which check it waits for, how long each check takes against its usual time, and what is next.

If [workers](monitoring.md#running-checks-on-other-machines) run the checks, **Landing** has a
place for each check that they can run at once, hatched where one runs. Pick a place to see what
that worker runs, for how long, and **Workers** at the top for all of them and what waits.

Pick the name of a check that runs to see what it prints, as it prints it. That shows where a
check hangs. The names are links in the list of workers, in work that is being checked and under
a stage. This needs `trib watch -page`. The output goes from `trib watch` to the page only while
somebody looks, and never to the repository. `trib watch` keeps the last 64 KB of each of the last
40 checks until it stops. Some tools print nothing until they are done, such as `go test` for a
package without `-v`.

A [hotfix](stages.md#hotfixes) is orange, on a line of its own beside the branch that starts at the
commit that the environment had. The line joins the branch at the commit that brought the
hotfix there, and is dotted while that is on its way. It is red if a person has to help. Work
begun with `trib hotfix` is orange from the start, and so is its way through the queue to the branch.

On wide screens the work is listed beside the river until you select something. The events are in
a panel at the right edge. It opens by itself when you pick or search for something, with what
happened to that, and goes when you close it. **Events** at the top opens it at any time, and it
then stays. Hide it beside something, and it stays hidden until you press **Events** again. In a
window below 1280 pixels it covers the lists, so there it only opens when you press that.
On a phone, search and its results sit above the river. When the queue is idle, the empty
stretches share a row. Details open full screen with matching events below them.

The river ends in the branch, drawn like `git log` with its tags: each stage is a label on
the commit it is at, so stages at the same commit share a line, and the commits between them
are what the later stage doesn't have yet. Beside the label is how far that is ahead of the next
environment. More than four commits between stages fold up. Pick a label to see how the branch
got there, newest at the top.

Choose a name at the top, and the work of that person stands out in the river and in the lists.
The browser remembers it, and it is in the address, so a link can show it too.

While a stage is on its way to a newer commit, a line of its own runs left of the branch,
from the commit it has passed to the one it will be at if all goes well, where its label
waits as an outline. The line is hatched while the checks run or trib deploys, with how long
that has taken and usually takes. It is dotted while something else goes first, and red with
a cross where a check failed.

The line of the branch gets darker at each stage's tag, and turns red where a check fails.
Commits that were quarantined leave it for a line beside it, and those that were put back
join it again. An hour after main was mended, that folds into one row, as do long stretches
in which nothing broke.

What happened is beside the river, newest first, and grows as it happens. On a phone it stays at
the bottom of the screen. Pick a stage, a commit or a piece of work, or search, and only the
events about that are left. Pick an event, and the river shows where the work or commit is
now. Close lets go of what you picked. The steps of a landing, of a stage that
checks a commit and of a promotion are one entry, which says how that stands and which checks
failed on the way. Open it to see each step.

The address says what you are looking at, such as `/landing`, `/stages/soak`, `/commits/74d9a485df14`
or `/promote/production/74d9a485df14`. The search, how work is grouped and what you opened follow
in the query, as in `/queued?work=feat/x`. So a link shows somebody else the same, and the back
button and a reload keep your place. A link to an open piece of work finds it after it has moved
on to another stretch, until it lands.

With an [adapter for your forge](landing.md#asking-for-a-persons-approval), each branch also shows its
pull request. Work that was neither pushed nor announced with `trib start` isn't there, and
branches nobody touched for two weeks are left out, unless their pull request is open and not
a draft.

While `trib run` or `trib watch` works, it publishes its progress to origin under
`refs/trib/live/`, one small commit that is replaced each time. So you can follow
a watcher from any clone, without access to the machine it runs on. A plain
`git fetch` ignores these refs.

`trib events` shows what happened, one line for each thing: work that was started, pushed,
handed over, held, handed back or landed, checks and searches that started and ended, tags
that moved, promotions, and times when the line was stopped. `-follow` keeps going, and
`-json` prints one object per line for programs, which have to put up with kinds that they
don't know. [EVENTS.md](events.md) has every kind and field. `trib run` and `trib watch` write these down under `refs/trib/events/`, in order,
and keep at least the last 5,000. A watcher that starts again finds out what others did in
the meantime, but not what happened to checks while it wasn't there. The page shows the same
beside the river.

One go at landing some work is a run: the work goes on top of the branch, is checked once,
and then it lands or it doesn't. Every event of a run has its id in `run`, and `base` has the
commit it started on. If a run fails with several pieces of work, the ones it is split into
name it in `from`. Each run begins with `run-started`, which has all of its work. If that already
passed in runs beside the landing, their ids are in `checked`, and they have the checks. A run that
lands nothing ends with `run-ended`, whose `state` says why.
The merges that a run lands have its id in their `Trib-Landed` trailer.

A landing is one piece of work on its way, from being handed over once until it lands, comes back
or is withdrawn (`work-withdrawn`), such as when it is handed over again. Events about it have its id in `landing`, and so has the trailer. `run-started`
has those of all the work in the run in `landings`. Work that is handed over again is on a new one. In Events, Activity groups each landing and folds routine branch deletions by day.
Open a landing for its runs, checks, failures and commit. Total time starts at handover.
Run time starts with checking, including earlier runs whose passes it used. Problems keeps
groups with failures, interruptions, holds and recoveries. All events shows each recorded
step and its number. Follow a number or the time of an expanded step to share a link to it.
Search by field with `kind:check-failed stage:fast` or `run:c0e2b8b19b51` as in [EVENTS.md](events.md). Landing is that same view, of the run that is being checked now.

The events are where trib's state comes from. Each one also has what it changed about the
queue, a stage or its promotions, so all of them together say how things are now. What is
under `refs/trib/live/` and `refs/trib/queue/` is the sum of that, kept up to date in the same
push so that nobody has to add it up. A landing is one push too: the branch, the event and
the queue change together, or not at all.

### How long checks take

`trib times` lists how long recent checks took, and the page shows that behind its dials. Use it
to see whether a change made your checks faster:

```
fast
  commit    finished          by      format  vet    test
  0254a07d  2026-12-23 02:12  commit  10ms    186ms  8.56s
  memory                              -       94 MB  612 MB
```

`commit` and `land` rows come from the evidence in commit messages, and `run` rows from
whatever last ran `trib run` or `trib watch`, which keeps the last 20. They are
often different machines, so compare rows of the same kind. `clean` rows are the hourly
checks from nothing, on the same machine as the `run` rows.

The `memory` row is the most that a check needed in any of the runs above it. Use it to see how
many checks fit on a [worker](monitoring.md#running-checks-on-other-machines): one that runs out of memory is
stopped by the system, and its checks start again. `trib status -json` has it for each run.

- It counts all programs that the check started, twice a second. A short peak can be higher than
  what it says, and a check that is over at once has none.
- It leaves out files that programs have open or in memory, because the system can take that back.
- trib only knows this on Linux. A container that a check starts isn't part of it.

Below that are the checks that failed and then passed on the same files, out of the last 50
times that happened. Leaving out environments, that means a check that isn't reliable, or one that
needed something a machine didn't have at first.

### Why a check ran again

In `trib events`, a check starting again can say that its inputs changed, a
pass on the same inputs was unavailable, or a platform, mute or trust rule
prevented reuse. The watcher compares recent passes for the same request
in memory. An absent explanation can mean it has no earlier observation.
A shared result says that another group was running the check already.
When a check times out the event names either its configured limit or
its usual duration. The worker and watcher logs use `result=timeout`.

A check can also lose the worker that it runs on, or make way for something more urgent. Then
`check-interrupted` says why, after how long and on which worker, and the check starts again
elsewhere. That isn't a failure and says nothing about the work:

```
landing Round totals (cart/total): test was interrupted after 5m33s on worker-7f9c: its worker went quiet
landing Round totals (cart/total): test started
```

A worker that goes quiet has often run out of memory.

Every `check-started` has an end, which is `check-passed`, `check-failed`, `check-interrupted` or
`check-stopped`. The last one says that the check doesn't go on, for example because another one
failed. `try` in these events counts how often the check started, for a landing run or for a
stage and its commit. Only a watcher that is killed can't write down the end.

### Finding what to speed up

`trib times` has single runs. `trib bottlenecks` says where to spend your time if landing takes
too long. This is from trib's own branch, with some lines left out:

```
$ trib bottlenecks
main, 100 landing runs from 2026-12-25 01:30 to 2026-12-25 22:00; -n looks at more

110 changes took 6m27s to land on average, usually 5m9s, and one in ten over 11m25s
  its own checks                   3m21s  52%
  in line behind other work        2m23s  37%
  runs with it that were given up  29s    8%
  runs with it that failed         14s    4%

60 runs passed their checks in 3m55s on average, of which the longest check took 2m35s

what would make those runs shorter, each by itself, and by how much at least
  checks as fast as in the clean run, which has them one at a time         1m33s  40%
  never waiting for a worker that has to start or is busy with other work  43s    18%
  one more check at the same time, on another machine                      16s    7%
  test-3 in half the time                                                  11s    5%
  lint in half the time                                                    4.9s   2%
```

If work was handed back in that time, the output also says why, most often first, with the files
that conflicted or the checks that failed:

```
10 changes handed back, while 184 landed
  conflict                                         6
    internal/server/web/page.css                   3
    internal/server/web/components/components.js   2
    internal/server/web/components/performance.js  1
    internal/server/web/components/whole.js        1
    internal/server/web/stream.js                  1
  check-failed                                     4
    test                                           2
    events-doc                                     1
    page                                           1
```

Work that came back twice counts twice, and one hand-back counts for each of its files. A file
that is often in that list may be worth splitting. [EVENTS.md](events.md#reasons) explains the reasons, and
`trib events -kind work-returned` has each hand-back.

- It plays each of these runs again from when its checks began and ended, in the same order and
  places. So a check that takes long but holds nothing up is far down in that list.
- The other checks take as long as they did. If the checks share a machine, they get faster too
  when one of them needs less of it, so expect a bit more than it says.
- When the first line is the one with the clean run, the machines are the limit. Then what counts
  is all that the checks do together, and not only the longest one.
- Halving one of several checks that are about as long gains little. Ask about all of them:
  `trib bottlenecks -if 'test*=50%'`, or `-if lint=10s`, which can be repeated.
- A second table has what each check costs in all, also after landing, how often it failed or was
  reused, how long it takes before a commit and in the clean run, and whether that changed lately.

The batch summary counts every change landed in these runs, including one
handed over before the window. The breakdown of waiting time needs the full
history of a change, so it can cover fewer changes. Worker seconds count
completed checks in the selected runs, including failures. A cancelled
check with no recorded duration contributes nothing.

A prediction counts as used if its base came true and its answer passed,
failed or led to a split. The overlap is an upper bound on verification
time saved. It ends when the prediction becomes the primary batch or the
last check finishes, whichever comes first. Only runs whose speculative
state survives in queue history can be counted.

It only looks at the last 100 landing runs, or as many as `-n` says, so it stays quick on a
busy branch. The events go back for some thousands of steps, which on a very busy branch can be
less than that. The first line says which time it is about. After a change to the
checks, `-since 2h` leaves out what ran before. `-json` has the same for tools.

The page changes by itself when there is something new, usually within a second or two of
trib saying so. For that, `trib watch` needs to know the page (`-page`, as for
[promoting](https://getstackit.github.io/trib/stages/#promoting)): it then tells the page whenever it did something. Otherwise, or if
that doesn't get through, the page looks every few seconds while someone has it open.

While `trib watch` listens to it, the page keeps up even if nobody looks, so it opens without
waiting for the remote. If it last looked less than a minute ago, it shows that first, and what is new
right after. Browsers keep the page's scripts and styles until a new version is out.

A tab that was open when `trib serve` was replaced says so if the new version has another page,
and offers to reload. It never reloads by itself. A reload keeps what you were looking at.

The page never writes to the repository and only accepts connections from the machine it runs on. To
let others in, set `TRIB_PASSWORD` to at least 20 random characters and pass an
address such as `-addr 0.0.0.0:7337`. The browser asks for the password, and any
user name works. Put HTTPS in front of it, or the password travels in the clear.

Two addresses answer without the password, so that a stage can check the page itself:
`/version` gives the commit it was built from, and `/health` says whether it can read
the repository. If it was built without git's information, put the commit in
`TRIB_VERSION`.

### Signing in with GitHub

With one password for everybody, nobody can be shut out alone, and a promotion only has the name
that somebody typed. `trib serve -people github` lets people sign in with their GitHub account
instead:

| Access to the repository on GitHub | On the page |
|---|---|
| write, maintain or admin | see everything, and promote |
| read, if the repository is private | see everything |
| read, if it is public, since everybody has that | nothing |

A promotion then has the name of the account. trib asks GitHub what somebody can do every 5
minutes, and right before they promote something. Whoever opens the page at least once
every 30 days stays signed in. While GitHub can't be asked, they can go on looking for an hour.

`TRIB_PASSWORD` is still needed, but only for programs: `trib watch` uses it, and `/metrics` takes it.
It no longer opens the page for people. To sign everybody out, change it. If GitHub is down for
long, `trib status` and `trib promote` go on without the page, or start `trib serve` without
`-people` to let the password in again.

It takes a GitHub App of your own, which may only read what the repository is called and who has
access to it:

1. Open this address with that of your page in place of `trib.example.com`, both times, and create
   the app: `https://github.com/settings/apps/new?name=trib-sign-in&url=https://trib.example.com&callback_urls[]=https://trib.example.com/signed-in&public=true&webhook_active=false&metadata=read`.
   Names of apps are unique on GitHub, so you may need another one. The app has to be public,
   because GitHub only lets the owner sign in to a person's private app. That lets nobody into your
   page. If only members of an organization need to sign in, it can be a private app of that
   organization. An app for several pages has a callback URL for each.
2. Generate a client secret and a private key on the app's page, and install the app on the
   repository.
3. Give `trib serve` the client ID, the client secret and the whole private key, as
   `TRIB_ADAPTER_GITHUB_SIGN_IN_ID`, `TRIB_ADAPTER_GITHUB_SIGN_IN_SECRET` and
   `TRIB_ADAPTER_GITHUB_SIGN_IN_KEY`. In the image, also set `TRIB_PEOPLE` to `github`, which
   adds `-people github`. Otherwise `trib-people-github` has to be on the `PATH`.

For a repository that isn't on github.com, [name your GitHub](monitoring.md#github-enterprise) too. For
[several projects](monitoring.md#several-projects), people sign in to `trib host -pages`. For another tool, [write an adapter](adapters.md#people).

### GitHub Enterprise

trib also works with GitHub Enterprise Server and with GitHub Enterprise Cloud on ghe.com. It has
been tested with made-up answers, and not with a real one yet.

- **Pull requests and stacks** need no setting. The adapters go by the address of the repository's
  remote. If that has another name for the server, set `GH_REPO` to `HOST/OWNER/REPO`. The token has
  to be from your GitHub.
- **Signing in, and connecting an account to `trib host`,** need `TRIB_ADAPTER_GITHUB_HOST` with only
  the host, such as `github.example.com` or `octocorp.ghe.com`. An account that is connected already
  stays where it is. In the addresses for creating an app, put your host in place of `github.com`.
- **The image** only knows the SSH key of github.com's server. For a clone over SSH from another one, set
  `TRIB_KNOWN_HOSTS` to its line for `known_hosts`, which your administrator can give you. If
  its certificate is from an authority of your own, build an image from this one that trusts it.

An internal repository counts as private, so everyone who can read it can look at the page. trib has
to reach your GitHub over https at the usual port. If your GitHub can't reach trib, it finds out what
is new by asking.

### Listening instead of asking

`trib land -wait` and `trib events -follow` ask the remote every 3 seconds whether there is
something new. With many agents that adds up. Give them the page's address, and they ask only
when the page says that something happened, or every 30 seconds in case they missed it:

```sh
export TRIB_PAGE=https://trib.example.org
export TRIB_NEWS_TOKEN=...   # the same as on the page
```

`trib land -wait` only hears about its own branch. Set `TRIB_NEWS_TOKEN` to a separate random
secret of at least 20 characters where `trib serve` runs too. It opens only `/changes.jsonl`,
which says that something happened and not what, so agents don't need the page's password, with
which they could promote. What happened still comes from the repository. If the page can't be
reached or refuses, the commands go on asking the remote as before. A page of `trib host` has no
such token, and the queue of a hotfix isn't on the page, so for those they ask the remote too.

### Scraping metrics

`GET /metrics` on `trib serve` returns Prometheus text format 0.0.4. Try
`curl -fsS http://127.0.0.1:7337/metrics` on a local page. The page's access
rules apply, including HTTP Basic authentication when you set `TRIB_PASSWORD`.
For a standalone password-protected page, set `TRIB_METRICS_TOKEN` to a
separate random secret of at least 20 characters. This lets a scraper read only
`GET /metrics`. Put the same token in the scraper's credentials file. Use HTTPS
when scraping across a network.

<!-- not tested: settings of Prometheus -->

```yaml
scrape_configs:
  - job_name: trib
    scheme: https
    scrape_interval: 30s
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/trib.token
    static_configs:
      - targets: [trib.example.org]
        labels:
          project: example
          branch: main
```

Scrape one instance per project and branch to avoid double counting. The server
labels series by stage, check and state. A failed snapshot or history read
returns HTTP 503, so monitor `up{job="trib"}` for failed scrapes.

`trib_time_to_land_seconds` measures handover through landing, including holds
and checks. A consolidated stack handed over once counts once. Each timed
request in a batch counts separately. The first scrape rebuilds the histogram
from `Trib-Landed` trailers in available first-parent history. Later scrapes
add new landings. Rewriting or truncating history can reset the totals. Rates
measure changes since scraping began, so historical totals don't backfill a chart.

Estimate p90 over the last day with PromQL. Use 0.50 for the median or 0.99 for p99.
Check the sample count alongside the estimate, especially on quiet branches.

```promql
histogram_quantile(0.90, rate(trib_time_to_land_seconds_bucket[1d]))
increase(trib_time_to_land_seconds_count[1d])
```

New watchers also record `trib_landing_phase_seconds`. Each timed request
contributes one observation per phase, including zeroes. Older landings with
only a total stay out of all four phase histograms.

| Phase | What the watcher measures |
| --- | --- |
| `approval` | Observed holds at the approval gate, including drafts, forge delays and stack validation |
| `queue` | Remaining time before the successful attempt, including dependencies and earlier attempts |
| `verification` | Wall time in verification on that attempt, including worker waits and retries |
| `merge` | Preparing the batch and building the final merges, up to the timestamp on this merge |

The four times add up to the recorded wait. `Trib-Landed` also has `retries`, the part of
`queue` in which checks of the work ran and failed, alone or among other work. The remote push happens afterwards.
Requests that overtake a batch using existing evidence have zero verification
time. A batch shares elapsed time across its requests, so these observations
measure user latency and should not be summed to estimate worker usage.

To see which phase contributed most to average latency over a day, graph
the following by `phase`. Each phase has its own distribution, so adding
phase percentiles won't give the end-to-end percentile.

```promql
rate(trib_landing_phase_seconds_sum[1d]) / rate(trib_landing_phase_seconds_count[1d])
```

For checks that [report their tests](setup.md#naming-the-tests-that-failed), compare
`trib_test_flaky_runs_14d` with `trib_test_runs_14d` to see how often they fail at random.
`trib_test_flaky_seconds_14d` is the time that this took, `trib_tests` the number of tests, and
`trib_tests_muted` how many of them are muted. A figure for each test isn't there, because their
names would be too many for Prometheus. `trib tests -json` has those.

Compare `trib_queue_requests` and `trib_queue_oldest_request_age_seconds` by
state to see where work is waiting. Age starts at handover. Returned work is
out of line. Compare `trib_pool_running_jobs` with `trib_pool_slots` while
`trib_pool_waiting_jobs` is positive. Check `trib_pool_unserved_kinds` for jobs
no worker can take. Queue and pool series appear only when reported.
`trib_stage_commits_behind`, `trib_stage_state` and `trib_check_last_duration_seconds`
show stage progress and the latest run of each check in recent timings.
`trib_check_last_peak_memory_bytes` is the [most memory](monitoring.md#how-long-checks-take) that it needed.

`trib_answer_seconds` is how long `trib serve` takes to answer, by `answer`: `page` for the
page itself, and `status`, `events`, `history`, `away`, `releases`, `manifest` (the review of a
promotion), `tests`, `code` and `message` (what a commit says) for what it asks for. It has every request that got past the login, also
those that failed or that somebody gave up on. The way to the browser is mostly not in it, and it
starts at zero whenever `trib serve` does. This shows the slowest answers:

```promql
histogram_quantile(0.95, sum by (answer, le) (rate(trib_answer_seconds_bucket[1h])))
```

### Tracing landings

`trib-traces-otlp` turns trib's events into [OpenTelemetry](https://opentelemetry.io) traces, so
that a landing can be looked at in Jaeger, Grafana Tempo or whatever else takes OTLP over HTTP. It
is a program of its own, next to trib's adapters. Run it anywhere with a clone:

```sh
docker run -d -p 127.0.0.1:16686:16686 -p 127.0.0.1:4318:4318 jaegertracing/jaeger:latest
trib events -json -n 5000 | trib-traces-otlp
```

That sends what the last 5,000 events say, and then exits. To keep sending each landing as it
ends, leave this running:

```sh
trib events -follow -json -n 5000 | trib-traces-otlp -new -page https://trib.example.org
```

`-new` leaves out what ended before it started. `-page` links each trace to its run on trib's page.
Landings that end while it isn't running are missing afterwards; the first command sends them too.
A landing has the same ids each time, but some servers show it twice if they get it twice.

Each piece of work is a trace, from when it was handed over until it landed, was handed back or
was dropped:

- `RUN land` is all of it. Time without anything below it is time in line.
- `held` is time that it had to wait for something, such as an approval, with the reason.
- `try` is one run of the checks, and the checks are below it. Work that was tried together has
  the same run in each of its traces, with the same `trib.run.id`, so don't add those up to find
  out how busy the workers were.

The names follow OpenTelemetry's
[conventions for CI/CD](https://opentelemetry.io/docs/specs/semconv/cicd/cicd-spans/), which are a
release candidate and can still change. What those have no name for starts with `trib.`.

| Variable | What it sets |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Where to send traces, without `/v1/traces`. It is `http://localhost:4318` if left out |
| `OTEL_EXPORTER_OTLP_HEADERS` | Headers such as a token, as `authorization=Bearer%20...` |
| `OTEL_RESOURCE_ATTRIBUTES` | What else to put on each trace, such as `deployment.environment.name=production` |
| `OTEL_SERVICE_NAME` | The name to list the traces under, instead of `trib` |

It sends JSON, and not protobuf or gRPC. If your server doesn't take that, put OpenTelemetry's
Collector in between.

## Watching from a server

`deploy/Dockerfile` keeps `trib watch` running on this repository. It needs one
variable, `TRIB_DEPLOY_KEY`: the private half of a GitHub deploy key with write
access, which reaches this repository and nothing else. It listens on no ports, unless you set
`TRIB_WORKERS`.

Checks run whatever is on main, so the container runs them as a separate user
with `-check-user`. They can't read the key, but they can read the repository and
use the network. Give the container no other secrets, and keep it off networks
with other services.

To use pull requests, set `TRIB_ADAPTER_GITHUB_TOKEN` too: a [fine-grained
token](https://github.com/settings/personal-access-tokens/new) for this repository alone,
with read-only access to pull requests. Checks can't read that either. Then add `forge:
github` to `trib.yaml`, after everything that reads it runs a version that knows the setting.

To let it promote on Railway, set `TRIB_ADAPTER_RAILWAY_TOKEN` to a project token for the
production environment, and `TRIB_ADAPTER_RAILWAY_SERVICES` to the services to deploy, such as
`page,watcher`. For another environment, such as a stage called `staging`, set
the same two with its name at the end: `TRIB_ADAPTER_RAILWAY_TOKEN_STAGING` and
`TRIB_ADAPTER_RAILWAY_SERVICES_STAGING`. For promoting from the page, set `TRIB_PAGE` to its address
and `TRIB_PASSWORD` to its password.

trib itself does hold the key. It is built into the image rather than from main,
so new code gets the key only when you deploy it. Deploy a commit you trust, and
don't redeploy on every push.

**Hearing from GitHub.** Without this, trib looks for new work every 10 seconds. With a webhook,
GitHub tells the page, and the page passes it on to the watcher over a connection that the
watcher opened, so the watcher still has no address. The watcher needs `TRIB_PAGE` and
`TRIB_PASSWORD` for that, as for promoting.

1. Make a secret, for example with `openssl rand -hex 32`. Set it as
   `TRIB_ADAPTER_GITHUB_WEBHOOK_SECRET` where the page runs.
2. In the repository's settings on GitHub, add a webhook. Its URL is the page's address with
   `/hooks/forge` at the end, its content type `application/json`, and its secret the same one.
3. Pick these events: pushes, pull requests, pull request reviews and issue comments.

While that works, trib only looks by itself every 30 seconds, and asks about pull requests every
5 minutes. If it then finds something that GitHub didn't tell it about, or the connection is
gone, it looks as often as before until it hears from GitHub again. So a message that is
lost, late or repeated does no harm. The page refuses what isn't signed with the secret.

By default it only moves tags. To land work too, start it with `tini -- trib-start
watch -land`. The key then writes to main as well. Add `-revert` or `-quarantine` to let it take out
what breaks main.

### Reading check logs

`trib-start watch` and `trib-start work` write check events as one JSON object per line.
Other messages, including output from failed checks, can still be plain text.
Set `TRIB_LOG_FORMAT=text` to keep the text summaries in the images. When you run
`trib watch` or `trib work` directly, set `TRIB_LOG_FORMAT=json` to get the events.

To count completed checks once, filter for `component=watcher` and `event=check.completed`.
Look at `stage`, `check`, `commit` and `result` (`passed` or `failed`). A failed check has
`level=error`. The watcher reports time waiting for a worker in `queue_ms`, preparation in
`setup_ms` and the check itself in `run_ms`. It reports reused passes as `check.skipped`,
cancellations as `check.canceled` and trouble running a check as `check.error`.

For a check run on another machine, find the same `job_id` in the worker logs. Each attempt
gets its own ID. When only some files matter, the worker's `commit` is the watcher's
`job_commit`. The worker reports its busiest moment during the job in
`worker.job.resources` as `peak_jobs`. When available, `cgroup_throttled_ms` covers the whole
worker during that time, so jobs that overlap can report the same throttling.

### Looking into a running trib

If `trib watch`, `trib work` or `trib serve` is slow, stuck or takes more memory than it should,
ask it what it is doing. Run this in its clone, which is `/srv/repo` in the images:

```sh
trib profile goroutines                       # what everything in trib watch waits for, as text
trib profile cpu -for 30s > cpu.pprof         # then go tool pprof cpu.pprof
trib profile heap -of serve > heap.pprof      # what holds memory
trib profile trace -for 10s > trace.out       # then go tool trace trace.out
```

A trace shows each check and each git command by name, under user-defined tasks and regions.
A profile that nobody asks for costs nothing, and it doesn't need a restart.

Profiles say a lot about a program, so they aren't on the page or on any port. trib offers them
at a socket in `.git/trib`, which only the user that runs trib can open. Checks that run as
another user can't.

### For your own project

`deploy/Dockerfile` is made for trib's own repository. For your project, use the images
published under `getstackit` starting with v0.3.0. They contain no project-specific tools or caches.

| Image | What for |
|---|---|
| `ghcr.io/getstackit/trib` | `watch`, the default, or `serve` for the page |
| `ghcr.io/getstackit/trib-worker` | running the checks, see [Running checks on other machines](monitoring.md#running-checks-on-other-machines) |

`ghcr.io/getstackit/trib` can also look after [several projects](monitoring.md#several-projects) with `host`.
Otherwise the images take the variables described here, and `TRIB_REPO`, the address of your repository. Run
checks on a worker, since the first image has only git.

The worker installs what your `mise.toml` asks for, with [mise](https://mise.jdx.dev), when a
check first needs it. So `go test ./...` finds the right Go, even if the check never mentions
mise. A check that declares its `files` has to include `mise.toml` for that. The image also
has a C compiler, Python and the usual tools for unpacking and downloading. If you
need more, such as a database, build an image from it:

```dockerfile
FROM ghcr.io/getstackit/trib-worker:latest
RUN apt-get update && apt-get install -y --no-install-recommends postgresql
```

Checks run as the user `checks`, without root. They don't get the container's variables. If
your tools need some, name them in `TRIB_ENV`, such as `TRIB_ENV="RUSTUP_HOME CARGO_HOME"`.
`TRIB_WITH` wraps shell checks with `mise exec --` in this image. A `mise:` check
already loads the tools and environment, so the worker skips that exact wrapper.
Custom wrappers still run. Workers receive the expanded command over the existing
protocol. Older workers with the default wrapper may load mise twice.

Allow for tool downloads on a cold worker. Mise can install the whole tool list,
including development tools. A project with a Cargo-backed tool may need Cargo in
its worker image. The checks user can reuse installed tools on the same worker.
Each worker needs its own tools and each check must prepare its own project dependencies.

### The image for trib itself

The image comes with this repository's build cache already filled, because a new
container would otherwise compile Go's standard library during its first check.
What checks leave behind lasts until the container restarts.

The same image shows the page if you start it with `tini -- trib-start serve`. It
listens on `PORT`, or 8080, and also needs `TRIB_PASSWORD`. Run it as a separate
container from the watcher. It never writes to the repository, so give it a
read-only deploy key.

It is also a [worker](monitoring.md#running-checks-on-other-machines) if you start it with `tini -- trib-start
work`. That needs no deploy key, only `TRIB_WATCHER` for the address, and
`TRIB_WORK_PASSWORD`. `TRIB_TAKE` and `TRIB_MOST` say what it takes. Set `TRIB_WORKERS` on the
watcher to the address to listen on, such as `:7338`, and the same password. To have more workers
when there is work for them, set `TRIB_SCALE` there, such as `1-2`, and `TRIB_ADAPTER_RAILWAY_WORKER`
to the name of the worker's service.

## Several projects

`trib host` looks after any number of repositories from one place, with one page for all of them.
Run it with the [TRIB image](monitoring.md#for-your-own-project) for v0.3.0 or later.

```sh
export TRIB_PASSWORD=...                      # at least 20 characters
docker run -d --name trib -p 8080:8080 -v trib:/data -e TRIB_PASSWORD ghcr.io/getstackit/trib host
```

Open it and add a project by its address. The first page starts with what needs somebody in any
project, such as a pull request to approve or a version to promote. Below that is each project, with
its work on the way, how far each environment is, and what landed last. For each one you get:

- its own page, with a list on top to go to another one
- a command that starts a worker for it on any machine with Docker
- a switch for landing. It is off at first, so trib checks main and moves the tags, and nothing else

Checks never run on the host itself, so a project needs a worker before anything happens. Workers
connect to the page's address, so they can be anywhere. A worker has the password of one project,
and can't reach another one. It says how a check goes in many short calls, so a proxy on the way
that cuts off long ones does no harm. `trib init` in a repository drafts its `trib.yaml`.

**On Railway.** Make a service from the image `ghcr.io/getstackit/trib`, with `tini -- trib-start host` as
its start command, a volume at `/data`, a public domain for port 8080, and the variables
`PORT=8080` and `TRIB_PASSWORD`. Half a gigabyte of memory is plenty, since it runs no checks. A
worker can be a second service from `ghcr.io/getstackit/trib-worker`, with the two variables from the
command that the page shows.

Each project runs as its own `trib watch` and `trib serve`, so one that breaks leaves the others
alone. Settings and clones are in `/data`, or in `-dir` for `trib host` without the image. Keep that
folder: the workers' passwords are made from a secret in it. `TRIB_PROJECTS`, such as
`one=https://example.com/you/one.git two=...`, adds projects at the start.

Everybody with the page's password can see and change all projects. With `-pages`, below, people can
sign in instead, and then each sees only their own.

**If each project has a `trib watch` of its own already,** `trib host -pages` only shows their pages in
one place. It runs no `trib watch`, needs no key that can push, and keeps nothing, so the projects are
those in `TRIB_PROJECTS` and nobody can change them on the page. In the image, that is `tini --
trib-start pages`. Tell each `trib watch` where its page is, such as `-page
https://trib.example.com/p/one`. You can put it where the page of one project was: name that one first,
and links to it, its webhook and its `trib watch` still get there.

**One watcher and the same workers for all projects** is `trib host -watch`. It has no page, only a
`trib watch` for each project in `TRIB_PROJECTS`, and one address where workers connect:

```sh
export TRIB_PROJECTS="one=https://github.com/you/one.git two=https://github.com/you/two.git"
export TRIB_WORK_PASSWORD=...
trib host -watch -addr :7338 -page https://trib.example.com -connect github -- -land -ahead
trib work -for http://watcher.internal:7338 -take fast=2,soak=1
```

- What comes after `--` goes to each `trib watch`.
- `-page` is the address of `trib host -pages` with the same projects in the same order. It takes
  its password from `TRIB_PASSWORD`.
- A worker takes work from all of these projects, and what it takes at once counts for all together.
  It follows when a project comes or goes. So it needs the tools of every project: have
  [mise](setup.md#projects-using-mise) install what each one asks for, rather than an image for each.
- `-scale 1-4 -scale-with railway` starts and stops workers for all projects together.
- `-connect github` logs in as a GitHub App, below. Without it, use addresses that git can push to by
  itself, such as `git@example.com:you/one.git` with an SSH key.

Checks of all projects run on the same machines, so put only projects together whose people trust each
other. What adapters are told in `TRIB_ADAPTER_...`, such as the token that deploys, goes only to the
project that `-deploys one` names. Without that no project gets it, and trib says so when it starts.
`-share TRIB_ADAPTER_GITHUB_` gives the variables that begin like that to all. The image does so, and
takes the name for `-deploys` from `TRIB_DEPLOYS`.

In the image, set `TRIB_PROJECTS` for `trib-start watch` and `trib-start serve`, and they do this and
`trib host -pages` instead of looking after one project.

To add one more, follow [these steps](add-project.md). What to know on Railway is on
[its own page](railway.md).

**The GitHub App of that watcher** takes the place of deploy keys and of `TRIB_ADAPTER_GITHUB_TOKEN`: to
add a project, install it on one more repository. [Make one](https://github.com/settings/apps/new), or
do it in your organization's settings, with

- no webhook and no callback address
- these repository permissions: read and write for contents and workflows, and read-only for pull
  requests and issues
- read and write for checks too, if trib should [say on each pull request where it
  stands](landing.md#asking-for-a-persons-approval). If you add that later, GitHub asks you to accept it for
  each account where the app is installed
- read and write for actions too, if a check should [run on GitHub
  Actions](monitoring.md#running-checks-on-github-actions). That can be added later in the same way

Set `TRIB_ADAPTER_LOGIN_GITHUB_APP_ID` to its App ID, which is a number, and
`TRIB_ADAPTER_LOGIN_GITHUB_APP_KEY` to a private key that you generate there. Only the adapter that logs
in gets those two. Each project's `trib watch` gets a login that works for an hour and for its own
repository. Don't use the app that people sign in with: the page has that one's key, and nobody who
gets into the page should be able to push.

If a rule on `main` requires GitHub's own checks, it refuses what the app pushes, since those checks
never ran on it. Take that requirement out, or move it to a ruleset with the app on its bypass list.

`trib host -pages -people github`, or `TRIB_PEOPLE=github` in the image, has people
[sign in with GitHub](monitoring.md#signing-in-with-github). They see the projects whose repositories they can push
to, or read if they are private, and hear nothing of the others. Install the app on all of those
repositories. A private app can only be installed on repositories of the account that owns it, so for
several accounts make it public: that lets nobody in who has no access.

**Repositories on GitHub.** "Connect an account" on the page makes a GitHub App that belongs to you
or your organization, and you choose which repositories it can see. Then you pick one from a list.
trib gets a login for each project that works for an hour and for that repository only, and GitHub
tells trib about pushes and pull requests at once if it can reach the page. The app may write code
and workflows, because landing does that, and read pull requests and comments. Its key stays in
`/data`. If a rule on GitHub protects main, let the app bypass it before you turn landing on.

Without that, a host reaches public repositories, and with `TRIB_DEPLOY_KEY` whatever that key opens.
GitHub takes a deploy key for one repository only. Outside the image, start it with
`trib host -connect github`, with `trib-connect-github` on the `PATH`. For a GitHub of your own, see
[GitHub Enterprise](monitoring.md#github-enterprise).

## Running checks on other machines

By default checks run where `trib watch` runs, and for a small project that is enough. With
workers, `trib watch` only coordinates: it merges, keeps the queue and moves tags, and every
command in `trib.yaml` runs elsewhere, including the runs that look for what broke.

```sh
# Both need the same password, of at least 20 characters.
export TRIB_WORK_PASSWORD=...
trib watch -land -workers :7338                                  # needs a key that can push
trib work -for http://watcher.internal:7338 -take fast=2,soak=1  # in a clone, or after git init
```

**What a worker takes.** The kind of a check is the stage it is for. `-take fast=4,soak=3 -most 5`
runs up to four checks of `fast` and three of `soak`, and never more than five in all. `other=1`
stands for the stages that it doesn't name. Without `-take`, a worker takes everything, as many
at once as the machine has cores. When there is a choice, checks that somebody waits for go
first, and those of earlier stages before later ones. Within a stage, checks that usually take at
most a quarter as long as its longest one go first, so a file that isn't formatted shows in
seconds. The others start with the longest, which gets all of them done soonest. A soak that is under way isn't stopped for
that, so leave room: with the numbers above, two places are never taken by soaks.

**Slow checks and landing.** While a worker runs checks that work has to pass to land, it gets
none of a later stage, since those would slow each other down. If all workers are busy with later
stages, one of them stops that, and it starts over when there is room. Work that nobody waits for,
such as checking again from nothing, also makes room for any other check, and later stages make room
for the checks of an [environment](stages.md#stages-and-environments). After 10 minutes of giving way, a check
runs next to the others. With two workers, both kinds go on at once. Checks of an environment are
short, so it is best if they never wait for a slow one: `-take fast=2,soak=1,other=1 -most 3`.

**What the jobs on a worker share.** They have one clone, one home directory and so the caches of
the build tools. Each has its own checkout and its own `TMPDIR`. `TRIB_SLOT` is a number from 0 that no
other job on the worker has at the time, for checks that need a port or a database.
[What stays between runs](checks.md#what-stays-between-runs) stays on each worker, and a check goes back to
the worker that ran it last if no other one has less to do.

**What it needs.** Workers connect to `trib watch`, so they can come and go. They fetch commits
from it too, with git, so they need no access to the remote and no key. That way they
also get merges that are being checked and are on no branch yet. They can't push anything.
The connection isn't encrypted. Keep it on a private network, or put something in front
that speaks HTTPS. Use `-check-user` on workers for the reasons [above](monitoring.md#watching-from-a-server).
Whoever has the password can read the repository and say that a check passed, so checks don't
get to see it.

**Stopping a worker.** On SIGTERM it takes no more work and stops when it has finished what it runs.
A second SIGTERM, or Ctrl-C, stops it at once, and then another worker gets its jobs. Whatever runs
it should wait for that: on Railway, set the service's draining time, such as 600 seconds.

**When a worker goes away,** or says nothing for 30 seconds, another one gets its job. A job
that did that to two workers counts as failed, since it may be why. If no worker takes a kind of
work, it waits, and `trib watch` never runs it itself. `trib status` shows the workers, what they
run and what waits, and so does `queue.worker.pool` in `trib status -json`.

[![Four workers with what each one runs, for how long, and a check that waits for a place](assets/demos/workers.png)](assets/demos/workers.png)

**As many as there is work for.** `trib watch` can start and stop workers through an
[adapter](adapters.md#workers):

```sh
export TRIB_ADAPTER_LOCAL_WORKER='trib work -for http://localhost:7338 -take fast=2'
trib watch -land -workers :7338 -scale 1-4 -scale-with local
```

When a check that somebody waits for has had no room for 15 seconds, there will be more workers,
up to four here. After 5 idle minutes, trib goes straight back to the minimum. Give each worker
a setup that takes every kind of work, or keep one that does running yourself.

With an adapter that lets checks finish on departing workers, such as [Railway](adapters.md#workers)
with a long enough draining time, trib can also shrink a busy pool. If the work fits on half the
workers (rounded up) for 5 minutes and nothing is waiting, trib asks for that many, down to the
minimum. For example, a few short checks after each other can leave four workers running. After
5 minutes trib asks for two. Once the new workers have connected and the old ones have finished,
another 5 minutes of light work can take it down to one. A check that has run for 5 minutes, or
usually does, keeps all the workers, since the draining time might cut it off and it would start
again from nothing. The local adapter waits for the whole pool to be idle.

## Running checks on GitHub Actions

Slow checks can run on GitHub's machines instead of your [workers](monitoring.md#running-checks-on-other-machines).
This is off unless a check asks for it:

```yaml
checks:
  integration:
    run: go test ./integration/...
    runs_on: github
```

trib still merges, keeps the queue and decides what lands. It pushes the merge under
`refs/trib/builds/`, starts a workflow for each such check, and takes the answer from the step that
runs it. That is quickest for checks that take minutes. Leave short ones on your workers, because
a machine at GitHub takes about 10 seconds to come and then has to get your tools.

Omit `runs_on` or use `runs_on: default` for the usual pool. When you name
a worker, only that worker can run the check. If it cannot answer, TRIB reports
the problem and leaves the check unresolved. Changing the worker changes what
counts as evidence.

On the Workers page, **On demand** lists each named worker. Select one to see
running jobs and recent results. **Adapter installed** means the watcher found
the program. GitHub checks permissions when a job starts. Each job gets its own
runner and uses no places in the connected pool.

To set it up:

1. Run `trib watch` [with workers](monitoring.md#running-checks-on-other-machines), and with `trib-exec-github`
   on its `PATH`. The image has it. Named workers require `-workers`.
2. Let its login write actions: `TRIB_ADAPTER_GITHUB_TOKEN`, or the app of [a watcher for all
   projects](monitoring.md#several-projects). For an app, add the permission in its settings, and then
   accept it for each account where it is installed.
3. Add this as `.github/workflows/trib-run.yml`, and land it before you use `runs_on`. The names of
   the file, the inputs and the step `Run` have to stay as they are, and so has the line that the
   step prints first. What comes before that step is up to you.

<!-- not tested: a workflow of GitHub, not a trib.yaml -->
```yaml
name: trib check
run-name: trib checks ${{ inputs.check }}
on:
  workflow_dispatch:
    inputs:
      kind: {required: true, description: Check or step}
      stage: {description: Stage name}
      secret_names: {description: Requested names}
      check: {required: true, description: Its name in trib.yaml}
      commit: {required: true, description: What to check}
      command: {required: true, description: What to run}
      began: {description: When the check began}
      fresh: {description: Whether to start without a cache, default: "false"}
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    timeout-minutes: 60
    steps:
      - uses: actions/checkout@v7
        with: {ref: "${{ inputs.commit }}", persist-credentials: false}
      # Set up your tools here.
      - name: Run
        env:
          COMMAND: ${{ inputs.command }}
          TRIB_BEGAN: ${{ inputs.began }}
          KIND: ${{ inputs.kind }}
          SECRET_NAMES: ${{ inputs.secret_names }}
        run: |
          echo "trib: the job starts here"
          test "$KIND" = check && test -z "$SECRET_NAMES" || exit 1
          sh -c "$COMMAND"
```

- `fresh` is `true` when a check failed and runs again to rule out a fluke. Skip your cache then.
- `trib commit` defers named checks to the watcher at landing.
- The checkout has only the [files](checks.md#checking-only-what-a-change-affects) that the check declares.
- While a check runs, trib shows a link to its log. It gets the text only if the check failed.
- A check can't use a named worker together with `tests`, `env` or `needs`.
- On a public repository, anyone can read the command and its output at GitHub.
- It makes about 12 requests a minute for each check that runs, out of the 5,000 an hour that GitHub allows.

### Running steps on the same worker

Repository steps with `run` or `mise` select workers just like checks.

```yaml
steps:
  publish:
    runs_on: github
    run: script/publish
    secrets: [TAP_TOKEN]
```

The workflow example above only accepts checks without credentials. For a step,
allow the expected `kind` (`step`), `check` (the step name), `stage`, and
`secret_names` (comma-separated names in order). Keep the dispatch on your
trusted branch, validate the commit, and bind only the requested names from
the execution environment. Run a fixed, reviewed command when granting write
access. Never pass a credential through a workflow input. TRIB does not send
local credentials or import GitHub job logs for a run requesting secrets.

A named step starts once. If TRIB loses the result, inspect the run before
retrying the promotion. Named steps cannot return `gives`. Checks can still
retry on the same worker type.
