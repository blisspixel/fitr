"""Negative controls for the separate release rebuild job."""

import hashlib
import importlib.util
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


SPEC = importlib.util.spec_from_file_location("verify_release", Path(__file__).with_name("verify_release.py"))
verify = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(verify)


class BuildTests(unittest.TestCase):
    def test_failed_middle_target_stops_dist(self):
        source = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            for name in ("Makefile", "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
                shutil.copyfile(source / name, root / name)
            compiler = root / "go"
            compiler.write_text('#!/bin/sh\ntest "$GOOS" != darwin\n')
            compiler.chmod(0o700)
            run = subprocess.run(["make", "dist"], cwd=root, capture_output=True, text=True,
                                 env=dict(os.environ, PATH=work + os.pathsep + os.environ["PATH"]))
            self.assertIn("darwin/amd64", run.stdout)
            self.assertNotEqual(run.returncode, 0)
            self.assertNotIn("windows/amd64", run.stdout)


class CompareTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.rebuilt = Path(work.name) / "rebuilt"
        self.rebuilt.mkdir()
        self.names = (
            "fitr-linux-amd64", "fitr-linux-arm64", "fitr-darwin-amd64", "fitr-darwin-arm64",
            "fitr-windows-amd64.exe", "fitr-windows-arm64.exe", "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md",
        )
        for name in self.names:
            (self.rebuilt / name).write_bytes(name.encode())
        self.manifest(self.rebuilt)
        self.candidate = Path(work.name) / "candidate"
        shutil.copytree(self.rebuilt, self.candidate)

    def manifest(self, folder):
        sums = "".join(hashlib.sha256((folder / name).read_bytes()).hexdigest() + "  " + name + "\n"
                       for name in self.names)
        (folder / "SHA256SUMS").write_bytes(sums.encode())

    def test_valid(self):
        verify.compare(self.candidate, self.rebuilt)

    def test_changed_file_even_with_matching_manifest(self):
        for name in self.names:
            with self.subTest(asset=name):
                path = self.candidate / name
                original = path.read_bytes()
                path.write_bytes(b"!" + original[1:])
                self.manifest(self.candidate)
                try:
                    with self.assertRaisesRegex(ValueError, name):
                        verify.compare(self.candidate, self.rebuilt)
                finally:
                    path.write_bytes(original)
                    self.manifest(self.candidate)

    def test_requires_exact_file_set(self):
        extra = self.candidate / ".extra"
        extra.touch()
        with self.assertRaises(ValueError):
            verify.compare(self.candidate, self.rebuilt)
        extra.unlink()
        for folder in (self.candidate, self.rebuilt):
            (folder / "fitr-linux-arm64").unlink()
        with self.assertRaises(ValueError):
            verify.compare(self.candidate, self.rebuilt)

    def test_both_manifests_wrong(self):
        for folder in (self.candidate, self.rebuilt):
            (folder / "SHA256SUMS").write_bytes(b"invalid\n")
        with self.assertRaisesRegex(ValueError, "SHA256SUMS"):
            verify.compare(self.candidate, self.rebuilt)

    def test_refuse_reference_to_self(self):
        with self.assertRaises(ValueError):
            verify.compare(self.rebuilt, self.rebuilt)

    def test_reject_link_to_matching_file(self):
        item = self.candidate / "NOTICE"
        item.unlink()
        item.symlink_to(self.rebuilt / "NOTICE")
        with self.assertRaises(ValueError):
            verify.compare(self.candidate, self.rebuilt)

    def test_reject_hard_link(self):
        item = self.candidate / "fitr-linux-amd64"
        item.unlink()
        os.link(self.rebuilt / item.name, item)
        with self.assertRaises(ValueError):
            verify.compare(self.candidate, self.rebuilt)


class InventoryTests(unittest.TestCase):
    def setUp(self):
        settings = {
            "GOOS": "windows", "GOARCH": "amd64", "-trimpath": "true", "CGO_ENABLED": "0",
            "vcs": "git", "vcs.modified": "false", "vcs.revision": "a" * 40,
        }
        self.info = {
            "Path": "github.com/blisspixel/fitr/cmd/fitr",
            "GoVersion": "go1.27.5",
            "Deps": [{"Path": "example.com/lib", "Version": "v1.2.3", "Sum": "h1:fixture"}],
            "Settings": [{"Key": key, "Value": value} for key, value in settings.items()],
        }

    def report(self):
        return verify.inventory("fitr-windows-amd64.exe", "e" * 64, self.info, "a" * 40,
                                "go1.27.5", "1.0.0", {"example.com/lib v1.2.3 h1:fixture"})

    def test_reports_verified_modules_for_one_image(self):
        report = self.report()
        self.assertEqual(report["bomFormat"], "CycloneDX")
        component = report["metadata"]["component"]
        self.assertEqual(component["hashes"], [{"alg": "SHA-256", "content": "e" * 64}])
        self.assertIn({"name": "fitr:revision", "value": "a" * 40}, component["properties"])
        self.assertEqual(report["components"][0]["purl"], "pkg:golang/example.com/lib@v1.2.3")

    def test_every_setting_must_match(self):
        for setting in self.info["Settings"]:
            with self.subTest(setting=setting["Key"]):
                value = setting["Value"]
                setting["Value"] = "changed"
                with self.assertRaisesRegex(ValueError, "identity"):
                    self.report()
                setting["Value"] = value
        self.info["Settings"].append(self.info["Settings"][0])
        with self.assertRaisesRegex(ValueError, "identity"):
            self.report()

    def test_refuse_missing_replaced_or_unverified_dependencies(self):
        dep = self.info["Deps"][0]
        for deps in ([], [dict(dep, Replace={"Path": "local"})], [dict(dep, Sum="h1:other")]):
            self.info["Deps"] = deps
            with self.assertRaisesRegex(ValueError, "module"):
                self.report()
