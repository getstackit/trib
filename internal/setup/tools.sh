# Gets the tools in mise.toml ready for the rest of a check in trib.yaml:
#   . scripts/tools.sh
# mise installs what is missing, once for each machine.

if ! command -v mise >/dev/null; then
  echo "install mise first, see https://mise.jdx.dev" >&2
  exit 1
fi
# Whoever runs this file trusts the repository already.
export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)"
mise install || exit 1
eval "$(mise env -s bash)"
