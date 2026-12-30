"""Offline checks for release verification. Run from the repository root."""
import hashlib
import io
from pathlib import Path
import runpy
import tarfile
import tempfile
import unittest

release = runpy.run_path("script/check-release")


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.dist = Path(temp.name)

    def build(self, version="1.2.3", omit=None):
        sums = []
        for target in release["TARGETS"]:
            path = self.dist / f"trib-{version}-{target}.tar.gz"
            with tarfile.open(path, "w:gz") as archive:
                for name in ["LICENSE", "trib", *(p.name for p in Path("adapters").glob("trib-*") if p.is_dir())]:
                    if name != omit:
                        item = tarfile.TarInfo(name)
                        item.size, item.mode = len(target), 0o755
                        archive.addfile(item, io.BytesIO(target.encode()))
            sums.append(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n")
        (self.dist / "checksums.txt").write_text("".join(sums))
        return path

    def test_notes_are_published(self):
        config = Path(".goreleaser.yaml").read_text()
        self.assertNotRegex(config, r"(?m)^changelog:", "it can keep out what --release-notes passes")

    def test_formula(self):
        for version in ["1.2.3", "1.2.3-SNAPSHOT-abcdef"]:
            self.build(version)
            formula = release["verify"](self.dist, version)
            self.assertNotIn("SNAPSHOT", formula)
            self.assertEqual(formula.count("releases/download/v1.2.3/"), 4)

    def test_corrupt_archive(self):
        self.build().write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "incorrect SHA256"):
            release["verify"](self.dist, "1.2.3")

    def test_missing_adapter(self):
        self.build(omit="trib-secrets-github")
        with self.assertRaisesRegex(ValueError, "unexpected files"):
            release["verify"](self.dist, "1.2.3")

    def test_incomplete_manifest(self):
        self.build()
        sums = self.dist / "checksums.txt"
        sums.write_text(sums.read_text().splitlines()[0])
        with self.assertRaisesRegex(ValueError, "missing checksums"):
            release["verify"](self.dist, "1.2.3")

    def test_published(self):
        from unittest.mock import patch

        self.build()
        tag = "refs/tags/v1.2.3"
        formula = release["verify"](self.dist, "1.2.3")

        def download(url, path):
            if path.name == "trib.rb":
                path.write_text(formula)
            else:
                path.write_bytes((self.dist / path.name).read_bytes())

        def git(args, **kwargs):
            if args[1] == "ls-remote":
                return f"object\t{tag}\ncommit\t{tag}^{{}}\n"
            if args[1] == "rev-parse":
                return head
            return original(args, **kwargs)

        published = release["published"]
        original = release["subprocess"].check_output
        with tempfile.TemporaryDirectory() as directory, patch.dict(published.__globals__, fetch=download), \
                patch.object(release["subprocess"], "check_output", git):
            head = "another"
            with self.assertRaisesRegex(ValueError, "promoted commit"):
                published(Path(directory))
            head = "commit"
            published(Path(directory))
            formula = "out of date"
            with self.assertRaisesRegex(ValueError, "Homebrew tap"):
                published(Path(directory))
