# Who trib trusts with what

trib trusts everyone who can push to the repository, people and agents alike. It doesn't trust
anyone else, including those who open pull requests from forks.

| Who | What they can do |
| --- | --- |
| **Can push to the repository** | Everything in it: land work, claim that a check passed, change the checks, promote. Nothing is signed to protect against them. `approval` in `trib.yaml` holds work for a person, but whoever pushes to main directly goes around it. |
| **Has the page's password** | See all that the page shows, and promote. On `trib host` also add and remove projects, see worker passwords and run draft checks on connected workers. |
| **Signs in to the page** with GitHub | Promote if they can push to the repository. In a private one, others who can read it only look. |
| **Has the page's token for news or metrics** | Hear that something happened, or read the figures, and nothing else. |
| **Has a worker's password** | Read repositories and report checks for every project its password covers. On `trib host -watch` this means all projects unless [worker pools](doc/src/railway.md#separate-worker-pools) restrict it. |
| **A check**, so any code that somebody hands over | Read the repository and use the network. A check can use credentials explicitly granted to it in `TRIB_SECRETS_FILE`. Treat anyone who can change the code it runs as having those credentials. With `-check-user` it can't read trib's keys and passwords, and on a worker that has several projects it can't reach the files or programs of another one's checks. Without that, it can read whatever trib itself can. |
| **An adapter or a hook** | It runs as trib does. Adapters see every `TRIB_ADAPTER_` variable, so also each other's tokens. |
| **A step from the repository** | It runs on a worker as a check does, and gets the secrets it names, subject to any project and step rules in `TRIB_SECRETS_FILE`. So whoever can land a change to one can use its secrets. Take only `release` on the worker that has them, or the code of other checks runs beside them. |
| **A step that decides about a promotion** | The newest commit on the branch says which it is and what it does, and not the commit that wants to go out. So whoever can land work can change it, but a hotfix can't. |
| **A secret provider**, `trib-secrets-<name>` | It runs as trib does. It receives its own `TRIB_PROVIDER_<NAME>_` variables and a reference chosen by the operator. Anyone able to replace its program, policy file or credentials can control what a step gets. |
| **An installed step**, `trib-step-<name>` | It runs as trib does, but gets only the secrets that it names, and none of the `TRIB_ADAPTER_` variables. |
| **The forge**, by webhook | Make trib look sooner. Its messages are signed, and trib then asks the forge or git itself. |
| **Anyone else** | Read `/health` and `/version` of a page. In a public repository they also see all that trib keeps in it, such as what a failed check printed. If whoever runs the page made it `-public`, they see all that it shows, and can change nothing. |

## What a stranger must not be able to do

Each of these has a test. A change that lets strangers send or read something new needs a line
here and a test too.

| A stranger must not | Test |
| --- | --- |
| Get a check skipped with evidence in a pull request, whether somebody merges, squashes or rebases it | `TestEvidenceOfStrangersDoesntCount`, `TestWhatCountsGoesByWhoBroughtItFirst` |
| Read or change anything on the page without its password | `TestPageNeedsThePassword` |
| Look at a page that isn't `-public` by signing in because its repository is public, or go on looking after losing access | `TestSigningInThatDoesNotWork`, `TestLosingAccess`, `TestStreamsExpireWithReadAccess` |
| Change anything on a page that is `-public`, pass for a program there, or learn why something is wrong | `TestGuestsOnlyLook` |
| Keep reading a public page after its repository stops being public or its visibility check expires without an answer | `TestGuestsNeedCurrentVisibility` |
| See a project that isn't public on a page that has one that is, or its name | `TestGuestsSeeOnlyPublicProjects` |
| Learn from the page why something is wrong | `TestPageSaysItsVersionWithoutAPassword` |
| Learn which projects a `trib host` has, or how they are | `TestStrangersDontLearnAboutProjects` |
| Get into one project with the password of another | `TestOneProjectsPasswordDoesntOpenAnother` |
| Take a step or a check with secrets on a pool limited to checks without secrets | `TestWorkersRestrictedToChecksWithoutSecrets` |
| Read a repository, take a job or report a result outside a worker's pool | `TestWorkerPools` |
| Read or change files of another project through a check, on a worker with `-check-user` | `TestAProjectsChecksCantReachAnothers` |
| Take jobs from `trib watch`, or answer them | `TestWorkersNeedThePassword` |
| Pass for the forge | `TestNewsThatIsNotFromGitHub`, `TestAConnectionGetsIntoAPrivateRepository` |
| Queue a pull request from a fork, even with a label or approval | `TestForksStayOutOfTheQueue` |
| Approve a pull request without write access | `TestPulls` |
| Promote or remove a project through the browser of somebody who knows the password | `TestPromoteFromTrib`, `TestOneProjectsPasswordDoesntOpenAnother` |
| Submit draft checks using a worker password or another site | `TestTryChecksBeforeFirstPush` |

## What this leaves to you

- **Read what you merge.** Merging a stranger's pull request runs their code in your checks, and a
  change to `trib.yaml` can turn the checks off.
- **Landing somebody's branch vouches for it.** If you push a stranger's commits to a branch of
  your own and run `trib land`, the evidence in them counts as yours. Commit them again without
  the `Trib-Evidence` lines if you don't want that.
- **Don't push a stranger's commits to main as they are.** Without a merge commit, trib can't tell
  them from its own if they claim to be. Merging, squashing and rebasing on GitHub are all fine.

## Reporting a problem

Please don't put the details in a public issue. Open one that only asks for a private way to
send them.
