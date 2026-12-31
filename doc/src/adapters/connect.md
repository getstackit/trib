# Connections

`trib host -connect github` runs `trib-connect-github` to let a person [connect a GitHub account](../monitoring.md#several-projects) on the page.

| `ask` | Asks for | Answer |
|---|---|---|
| `connect` | where to send the person, who comes back to `back` with `state` | `tool`, `action`, `fields`: a form that the browser posts |
| `connected` | what to remember, given the `query` that they came back with | `name`, `manage`, `kept` |
| `repositories` | what the connection reaches | `repositories`, each with `name` and `url` |
| `access` | a login for the repository at `url` | `user`, `password`, `ends`, and optionally `password_file` and `env` |
| `which` | which repository something sent to `hook` is about | `url`, or `refused` if the tool didn't send it |

- Put what you need to remember into `kept`. trib stores it, hands it back, and shows it to nobody.
- `trib host -watch -connect github` stores nothing, and only asks for `access`, without `kept`. Go by variables that begin with
  `TRIB_ADAPTER_LOGIN_` then, which no other program gets.
- `password_file` names a variable that tells the project's other adapters which file has the password, and `env` has more variables for them.
  All begin with `TRIB_ADAPTER_`.
