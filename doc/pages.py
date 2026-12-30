"""Add ADAPTERS.md, EVENTS.md and the current CLI help to the pages in src."""

import os
import re
import subprocess
from pathlib import Path

from mkdocs.plugins import event_priority
from mkdocs.structure.files import File

ROOT = Path(__file__).resolve().parents[1]


@event_priority(100)  # Register pages before llmstxt collects them.
def on_files(files, config):
    def add(name, content):
        files.append(File.generated(config, name + ".md", content=content))

    for name in ("adapters", "events"):
        content = (ROOT / f"{name.upper()}.md").read_text()
        add(name, content.replace("](doc/src/", "]("))

    if os.environ.get("DOCS_WITHOUT_CLI"):  # the docs check, which hasn't got trib's code
        help_text = "Left out of this build."
    else:
        help_text = subprocess.check_output(["go", "run", "./apps/trib", "help"], cwd=ROOT, text=True)
    add("cli", f"# CLI commands\n\nOutput of `trib help` from this checkout.\n\n```text\n{help_text}\n```")


def on_serve(server, **_):
    server.watch(str(ROOT / "internal/cli"))


def on_page_markdown(markdown, **_):
    """Put the dark picture beside each light one. site.css shows the one that fits."""
    def both(match):
        light, name = match[0], match[2]
        if not (ROOT / f"doc/src/{name}-dark.png").exists():
            return light
        return light + light.replace(f"{name}.png", f"{name}-dark.png")

    return re.sub(r"\[!\[([^\]]*)\]\((assets/demos/\w+)\.png\)\]\(\2\.png\)", both, markdown)
