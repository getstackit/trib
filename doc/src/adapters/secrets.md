# Secrets

The operator names the provider in [TRIB_SECRETS_FILE](../release-script.md#use-a-secret-provider). `provider: store` runs
`trib-secrets-store`, from an absolute path on `PATH` that others can't write to. Such a name has only lowercase letters and digits, and begins with a letter.

```json
{"version":1,"ask":"secret","ref":"shop/live/upload"}
```

```json
{"value":"example"}
```

It runs from `/`, not in a clone, with only `PATH` and the variables that start with `TRIB_PROVIDER_STORE_`. An answer has up to 64 KiB. trib
throws away what it prints to standard error, and doesn't go on with an older answer if it fails. Keep the provider and its login away
from the user that runs checks.

## GitHub App tokens

`trib-secrets-github` makes tokens that are good for one repository and one hour. A step has to be done with one by then.

1. Install a GitHub App on the repositories, on GitHub.com, with the access to contents that you need.
2. Install the adapter on the machine that runs the step. Set `TRIB_PROVIDER_GITHUB_APP_ID`, and `TRIB_PROVIDER_GITHUB_KEY_FILE` to the
   absolute path of the App's PEM key, which only the account running TRIB can read. Run checks and steps as another account.
3. Name the secrets in `trib.yaml`, as in `secrets: [GITHUB_TOKEN, TAP_TOKEN]`, and say in `TRIB_SECRETS_FILE` what each is. `ref` has the
   installation's ID, the repository's ID, and `read` or `write`:

<!-- not tested: machine policy for the GitHub App provider -->
```yaml
- {name: GITHUB_TOKEN, provider: github, ref: 123/456/write, steps: [publish]}
- {name: TAP_TOKEN, provider: github, ref: 123/789/write, steps: [publish]}
```
