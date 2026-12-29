# Your first verified commit

Already have a project? [Adopt TRIB with your existing checks and Git workflow](adopt.md).

Try TRIB in a new local repository. You'll run one check, inspect its evidence and see the same check skipped when TRIB verifies `main`. You need Git 2.38 or newer with a configured author, and Linux or macOS.

## Install the CLI

Starting with v0.3.0, install the stable CLI and its adapters together with Homebrew.

```sh
brew install getstackit/tap/trib
trib --version
```

To build the CLI from the main branch with Go, run

```sh
go install github.com/getstackit/trib@main
trib help
```

This installs the version on `main`, which the [CLI reference](cli.md) follows. Tagged releases may have fewer commands.

If your shell can't find `trib`, add Go's install directory to your PATH. By default that's `$(go env GOPATH)/bin`.

## Define one check

Start with a commit that defines a stage named `fast`. Its only check looks for a line containing exactly `hello`.

```sh
git init -b main trib-demo
cd trib-demo
cat > trib.yaml <<'EOF'
checks:
  greeting: grep -qx hello greeting.txt

stages:
  - name: fast
    checks: [greeting]
EOF
git add trib.yaml
git commit -m "Configure trib"
```

## Check a change

```sh
echo hello > greeting.txt
git add greeting.txt
trib commit -m "Check the greeting"
git log -1 --format=%B
```

Look for a `Trib-Evidence: greeting` trailer in the message. Its key identifies the input files and command that passed.

## Verify main

```sh
trib run -local
trib status -local
```

The output should say `skip` for the greeting check and show `confidence/fast` at your new commit. The files and command still match the evidence. Using `-local` keeps the tag in this repository.

## See a failure before it lands

Change the greeting and try to commit again.

```sh
echo goodbye > greeting.txt
git add greeting.txt
trib commit -clean -m "Update the greeting"
```

The check looks for `hello`, so the command exits with status 1. Your change stays staged. Run `git diff --cached` to inspect it. To keep the change and satisfy the check, put each greeting on its own line.

```sh
printf 'hello\ngoodbye\n' > greeting.txt
git add greeting.txt
trib commit -m "Add a farewell"
trib run -local
```

The new commit has its own evidence, and `confidence/fast` advances to it.

Ready to work with a team? [Try TRIB alongside your existing CI](adopt.md) or [configure your own checks](setup.md).
