# Keeps `trib watch` running against this repository, or `trib serve` if it is
# started with `serve`. Build it from the root:
#   docker build -f deploy/Dockerfile .
FROM golang:1.27.5-trixie

COPY --from=jdxcode/mise:2026.12.16 /usr/local/bin/mise /usr/local/bin/mise
COPY --from=golangci/golangci-lint:v2.16.0 /usr/bin/golangci-lint /opt/lint/bin/golangci-lint
COPY --from=ghcr.io/astral-sh/uv:0.11.32 /uv /opt/uv/bin/uv

# The check of the page's design opens it in this browser. Debian's own package is twice as large.
COPY --from=chromedp/headless-shell:160.0.8195.45 /headless-shell /opt/headless-shell
RUN ln -s /opt/headless-shell/headless-shell /usr/local/bin/chromium-headless-shell

# trib and the checks it runs leave orphans behind, which tini cleans up.
# What comes after tini is for the browser.
RUN apt-get update && apt-get install -y --no-install-recommends tini python3 libnspr4 libnss3 fonts-dejavu-core && rm -rf /var/lib/apt/lists/*

# https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints
RUN echo 'github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl' > /etc/ssh/ssh_known_hosts

# This trib holds the key, so it comes from the deployed commit, not from main.
WORKDIR /src
COPY . .
RUN go build -o /usr/local/bin/ ./apps/trib ./adapters/trib-pack-go ./adapters/trib-pack-node ./adapters/trib-forge-github ./adapters/trib-exec-github ./adapters/trib-connect-github ./adapters/trib-people-github ./adapters/trib-stacks-stackit ./adapters/trib-deploy-railway ./adapters/trib-deploy-github-release ./adapters/trib-secrets-github ./adapters/trib-hook-policy ./adapters/internal/trib-hook-release-notes ./adapters/internal/trib-hook-proven-landing ./adapters/trib-workers-railway && install -m 755 deploy/start /usr/local/bin/trib-start

# Checks run as this user. It has no way back to root, and git lets it read the
# repository even though root owns it.
RUN chromium-headless-shell --version && useradd --create-home checks \
	&& find / -xdev -type f -perm /6000 -exec chmod a-s {} + \
	&& git config --system safe.directory '*'

# Register the bundled tools once so parallel checks can start offline.
RUN setpriv --reuid=checks --regid=checks --clear-groups \
	env -i PATH="$PATH" HOME=/home/checks sh -ec 'cd "$HOME" && \
	mise link "go@$(go env GOVERSION | cut -c3-)" /usr/local/go && \
	mise link "golangci-lint@$(/opt/lint/bin/golangci-lint version --short)" /opt/lint && \
	mise link "uv@$(/opt/uv/bin/uv --version | cut -d" " -f2)" /opt/uv'

# The same for what the docs check gets from PyPI.
RUN setpriv --reuid=checks --regid=checks --clear-groups \
	env -i PATH="$PATH" HOME=/home/checks UV_PROJECT_ENVIRONMENT=/tmp/docs sh -ec \
	'cd doc && /opt/uv/bin/uv sync --quiet --frozen && rm -r /tmp/docs'

# Fill their build cache, or the first check after every deploy compiles the
# standard library. What needs the engine has flags of its own, which are in
# script/with-engine, so this fills the cache for both. Build the test
# packages without linking throwaway binaries.
#
# Lint and Go tools key dependencies by their absolute paths. Warm the
# template where the worker copies it for trib, with the same Go path
# that mise sets when it runs the checks.
# Remove the link in this layer so each project still gets a private home.
RUN ln -s checks /home/checks-trib && \
	setpriv --reuid=checks --regid=checks --clear-groups \
	env -i PATH="$PATH" HOME=/home/checks-trib MISE_TRUSTED_CONFIG_PATHS=/src \
	mise exec -- sh -ec 'go list -export -test ./adapters/... ./internal/ui/design >/dev/null && \
	go tool gotestsum --version && \
	script/with-engine both go vet ./... && \
	script/lint --all && \
	script/proof && \
	script/with-engine both go list -export -test ./... >/dev/null && \
	script/with-engine both go tool gotestsum --version' && \
	unlink /home/checks-trib

# The images for other projects have no default, see deploy/images.
ENV TRIB_REPO=git@github.com:getstackit/trib.git

WORKDIR /srv
ENTRYPOINT ["tini", "--", "trib-start"]
CMD ["watch"]
