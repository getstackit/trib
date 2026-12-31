# Why TRIB?

Coding agents can work on ten branches at once. Your team still has one `main`. Every time a branch lands,
the next branch has to work with code its author may never have tested. Someone has to decide which checks to repeat,
which changes can go in together and who should pick up a failure.

TRIB is a self-hosted merge queue for Git. Each agent can hand over its branch and move on. TRIB checks
the proposed merge against the latest `main`, lands what passes and gives the agent a way to reproduce what failed.

## How two passing branches break checkout

A shop's API returns both `available: true` and `stock: 3`. The cart reads `available` to decide whether to
let a customer buy an item. Two agents start from that version.

- On `cart`, one agent shows the remaining quantity and disables the Buy button if `stock` is zero or missing.
  Checkout passes because the API still sends `stock: 3`.
- On `stock-api`, another agent removes `stock` because the cart doesn't use it. Checkout passes because the
  original cart only reads `available`.

Git can merge the files cleanly. **Together, the changes make an item that's in stock look sold out.**
Neither branch's test result tells you whether a customer can buy it after the merge.

## Spend CI time on what changed

If you wait until after the merge to run the full suite, you find out about the break on `main`.
Running the suite before each merge catches the problem earlier, but every branch waits for checks that
may have just passed on the same files.

Each agent runs `trib commit` to record which checks passed and `trib land` to queue the branch. The
[watcher](setup.md#turn-on-the-merge-queue) tries both branches together.

[![TRIB reuses the web and API checks and runs checkout once on both branches together. If the batch fails, TRIB tests smaller groups to find which branch to hand back.](assets/landing.svg)](assets/landing.svg)

The web tests [declare their inputs](checks.md#checking-only-what-a-change-affects) as `web/`. Those files are
identical to what passed on `cart`. The API tests only need `api/`, which matches `stock-api`. The checkout test uses both,
so **neither agent has run it on these inputs**.

We ran a small version of this example in a local Git repository. Here are the relevant lines from `trib watch -land`.

```text
landing 2 together (cart, stock-api)
  skip  web          already passed, evidence in 64d97716
  skip  api          already passed, evidence in 4219b3fe
  FAIL  checkout     run 38ms, setup 5ms, queue 0s
```

The queue can only catch what you test. Keep a check that exercises the parts together in the first stage
if a break between them should block a merge. A check without a `files` list sees the whole project.
[Reuse also depends on the command, parameters and platform](checks.md#evidence).

## Keep agents working

TRIB tries smaller groups when a batch fails. In this run the cart change could land on its own.
The API change still failed against the new `main`, so TRIB handed it back. The broken combination
never reached `main`.

```text
$ trib reconcile stock-api cart
handed back   4219b3fe stock-api
  checkout failed once merged with main at 7e6b566b
  …
landed        64d97716 cart
```

The API agent can [reproduce the failure](recovery.md#a-branch-came-back) with the steps from
`trib explain -only stock-api`. In this case the test said `Expected to add an in-stock item to the cart, got Sold out`.
The team can keep `stock` until the cart stops using it.

The agent doesn't have to sit watching CI. It can start another branch after `trib land`. The next `trib commit`,
`trib start` or `trib land` in that clone reports returned work. The [agent skill](agents.md) tells it how to pick up the fix.

You can [require approval](landing.md#asking-for-a-persons-approval) for paths such as database migrations. The dashboard shows which review
helps the most. Here, two changes wait for pull request #32:

[![The shop dashboard shows two changes waiting on review of the search box, alongside work already being checked.](assets/demos/review.png)](assets/demos/review.png)

## Separate landing from releasing

A branch can be ready for `main` while a longer test is still running in staging. Put checks that must pass before
merging in the first [stage](stages.md) and slower release checks in later stages. Before you deploy,
`trib promote production` shows exactly what would change and which checks passed.

[![The production preview shows a verified candidate, the checks behind it and two items worth reviewing.](assets/demos/promotion.png)](assets/demos/promotion.png)

## When to use TRIB

If your team spends time rebasing passing branches, rerunning the same checks or tracking down who should fix
a failed merge, [try TRIB alongside your CI](adopt.md). Keep your pull requests and compare the results before
letting TRIB merge anything.

If you rarely have two branches ready at once, you can use [local checks](quickstart.md) without running a queue.
TRIB checks the [end result of a batch](landing.md#landing-work). An intermediate commit can be broken.
If you need to check branches one at a time, [limit the batch](landing.md#tuning-the-queue) with `trib watch -land -batch 1`.

## What you need

- **To try it:** [a local repository](quickstart.md), without a server.
- **To share a queue:** a Git remote with atomic pushes, and a machine that runs `trib watch -land` and can push to `main`. Add
  [workers](monitoring.md#running-checks-on-other-machines) when you need more capacity.
- **Trust in everyone who can push.** Evidence is unsigned, and checks run code from the submitted branch. If you have to verify what every
  contributor claims, TRIB doesn't fit. Read the [trust model](https://github.com/getstackit/trib/blob/main/SECURITY.md) first.

[Adopt TRIB in your project →](adopt.md){ .md-button .md-button--primary data-umami-event="adopt" }
