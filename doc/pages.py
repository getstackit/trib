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


def help_rows(text):
    """The left column has a usage line, then one row per option. Long usages get a line of their own."""
    usage, *rows = re.split(r"\n      (?=\S)", text.rstrip())
    first = usage.splitlines()[0]
    # Descriptions start in column 42, including when only one space separates them.
    if first[40:41] == " " and first[41:42].islower():
        first = first[:41]
    options = []
    for row in rows:
        flag, description = re.split(r"\s{2,}", row, maxsplit=1)
        options.append((flag, " ".join(description.split())))
    return first.strip(), options


def add_help(files):
    commands = command_help()

    def section(match):
        heading, name, example = match.groups()
        usage, options = help_rows(commands.pop(name))
        result = f"{heading}\n\n"
        if usage != heading.removeprefix("## "):
            result += f"`{usage}`\n\n"
        result += example.strip() + "\n\n"
        if options:
            result += "| Option | Effect |\n| --- | --- |\n"
            for option, effect in options:
                result += f"| `{option}` | {escape(effect, quote=False)} |\n"
        return result + "\n"

    for page in files.documentation_pages():
        if page.src_uri.startswith("cli/"):
            page.content_string = re.sub(
                r"^(## trib ([a-z-]+)[^\n]*)\n(.*?)(?=^## |\Z)", section, page.content_string, flags=re.M | re.S
            )

    # A new command is searchable even before it gets a worked example.
    index = files.get_file_from_path("cli.md")
    for name, text in commands.items():
        index.content_string += f"\n## trib {name}\n\n```text\n{text}```\n"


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
