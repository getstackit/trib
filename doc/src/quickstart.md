# Your first verified commit

Run one check in a new local repository, and see TRIB skip it when it verifies `main`. To use a project that you have, go to
[Adopt TRIB](adopt.md) or [connect a GitHub repository on Railway](railway.md#check-a-github-repository).

[Deploy on Railway →](https://railway.com/deploy/trib){ .md-button }

## Install the CLI

You need Linux or macOS, and Git 2.38 or newer with a configured author.

```sh
brew install getstackit/tap/trib
```

[Go can install it too](setup.md#install-the-cli).

If you use Claude Code or Codex, you can install the [TRIB skill](agents.md) for your account.

```sh
trib agent install
```

If your team [uses Stackit](stackit.md), run `stackit agent install` too. The local demo works without either skill.

## Define one check

This one looks for a line with exactly `hello`:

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

The message now has a `Trib-Evidence: greeting` line. It says for which files and command the check passed.

## Verify main

```sh
trib run -local
trib status -local
```

This says `skip` for the check, since the files and the command are still the same. The tag `confidence/fast` is now at your commit. `-local`
keeps it in this repository.

## See a failure before it lands

```sh
echo goodbye > greeting.txt
git add greeting.txt
trib commit -clean -m "Update the greeting"
```

The check fails, so nothing is committed and your change stays staged. Mend it and commit again:

```sh
printf 'hello\ngoodbye\n' > greeting.txt
git add greeting.txt
trib commit -m "Add a farewell"
trib run -local
```

Next, [try TRIB alongside your CI](adopt.md) or [configure your own checks](setup.md).
