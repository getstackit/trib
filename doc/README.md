# Building the docs

Install Go (see [mise.toml](../mise.toml)) and [uv](https://docs.astral.sh/uv/).
From this directory, run the preview server and open the URL it prints.

```sh
uv run --locked mkdocs serve
```

Build the static site in `_site/` with the same strict validation used for publication.

```sh
uv run --locked mkdocs build --strict
```

`mise run test:docs` does the same, but leaves out the output of `trib help`. It is TRIB's `docs`
check, which runs when a page, `ADAPTERS.md` or `EVENTS.md` changes.

Pages live in `src/`. The build adds [ADAPTERS.md](../ADAPTERS.md) and [EVENTS.md](../EVENTS.md) as `adapters.md`
and `events.md`. For a new command, add a `## trib name` section with an example to the relevant page in
[src/cli](src/cli) and link it from [the command index](src/cli.md). The full build fills in the syntax and
options from the command's help.

A new page needs a line in the navigation and in the sections for `llms.txt`, where agents choose by its description,
both in `mkdocs.yml`.

The [README](../README.md) only introduces TRIB and links here. Describe a feature on its page
in `src/`. Tests fail when a page gets too long, a setting or variable isn't on any page, or a link leads nowhere.

## Publishing

The site assumes the GitHub Pages path `https://getstackit.github.io/trib/`.
For another host, change `site_url` before building. To publish on GitHub,
select GitHub Actions as the Pages source. The **Publish documentation**
workflow then runs on every push to `main`, and you can also run it by hand.

## Usage measurement

The published site reports visits to the same Umami as Stackit's docs, as a website of its own.
Only builds with `CI` set include the script, so previews on your machine count nothing.

`quickstart` and `adopt` count clicks through to those pages from the homepage, and `adopt` also
from the product tour. `copy-install` counts copies of the install command. It doesn't
say whether the installation worked.

## Refresh the examples

From this directory, use Go, Git, VHS 2, ffmpeg and DejaVu Sans Mono for
the terminal sessions. The dashboard capture uses Playwright with Chromium.

```sh
python3 vhs/record.py
uv run --no-project --with playwright==1.63.0 playwright install chromium
uv run --no-project --with playwright==1.63.0 python vhs/dashboard.py
```

Both scripts build the CLI from this checkout and use temporary repositories.
The terminal demos use the quickstart configuration. The queue and stage views use
sample branches and confidence tags with a local bare remote. The other
views use the dashboard's own [sample reports](../internal/ui/web/components/samples)
at `/components/whole.html` in the same local server.
Each dashboard view is taken in light and dark, such as `queue.png` and `queue-dark.png`.
Pages link to the light one, and the site shows the one that fits.
To use a Chromium you already have, set `CHROMIUM` to its path.
Run the last command whenever the dashboard changes how it looks. `trib` doesn't check that.
Review and commit the MP4 and PNG files in `src/assets/demos/` with their sources.
