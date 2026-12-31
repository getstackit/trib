"""Add ADAPTERS.md, EVENTS.md and the current CLI help to the pages in src."""

from html import escape
import os
import re
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

from mkdocs.plugins import event_priority
from mkdocs.structure.files import File

ROOT = Path(__file__).resolve().parents[1]


@event_priority(100)  # Register pages before llmstxt collects them.
def on_files(files, config):
    def add(name, content):
        files.append(File.generated(config, name + ".md", content=content))

    for name in ("adapters", "events"):
        content = (ROOT / f"{name.upper()}.md").read_text()
        # Setup guides link to the public site from GitHub. Keep previews on the local site.
        if name == "adapters":
            content = re.sub(r"https://getstackit\.github\.io/trib/([a-z/-]+)/", r"\1.md", content)
        add(name, content.replace("](doc/src/", "]("))

    if not os.environ.get("DOCS_WITHOUT_CLI"):
        add_help(files)


def command_help():
    """The overview lists the commands. Only individual help includes shared flags."""
    with TemporaryDirectory() as tmp:
        trib = Path(tmp) / "trib"
        subprocess.run(["go", "build", "-o", trib, "./apps/trib"], cwd=ROOT, check=True)
        overview = subprocess.check_output([trib, "help"], text=True)
        names = re.findall(r"^  trib ([a-z-]+) ", overview, re.MULTILINE)
        return {name: subprocess.check_output([trib, "help", name], text=True) for name in dict.fromkeys(names)}


def help_section(text, heading, example=""):
    """Split the two columns of help, keeping wrapped descriptions together."""
    rows = []
    for row in re.split(r"\n      (?=\S)", text.strip()):
        label, description = re.split(r"\s{2,}", row, maxsplit=1)
        rows.append((label, escape(" ".join(description.split()), quote=False)))

    (usage, summary), *options = rows
    result = f"{heading}\n\n"
    if usage != heading.removeprefix("## "):
        result += f"`{usage}`\n\n"
    if not example:
        example = summary[0].upper() + summary[1:].rstrip(".") + "."
    result += example.strip() + "\n\n"
    if options:
        result += "| Option | Effect |\n| --- | --- |\n"
        for option, effect in options:
            result += f"| `{option}` | {effect} |\n"
    return result + "\n"


def add_help(files):
    commands = command_help()

    def section(match):
        heading, name, example = match.groups()
        return help_section(commands.pop(name), heading, example)

    for page in files.documentation_pages():
        if page.src_uri.startswith("cli/"):
            page.content_string = re.sub(
                r"^(## trib ([a-z-]+)[^\n]*)\n(.*?)(?=^## |\Z)", section, page.content_string, flags=re.M | re.S
            )

    # A new command is searchable even before it gets a worked example.
    if commands:
        index = files.get_file_from_path("cli.md")
        links = " ".join(f"[`{name}`](#trib-{name})" for name in commands)
        index.content_string = index.content_string.replace("<!-- more commands -->", f"| Other commands | {links} |")
        for name, text in commands.items():
            index.content_string += "\n" + help_section(text, f"## trib {name}")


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
