"""Verify a release against a local rebuild without executing either binary set."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys


# Enforce the published contract even if a build accidentally drops a target.
TARGETS = {
    "fitr-" + system + "-" + arch + (".exe" if system == "windows" else ""): (system, arch)
    for system in ("linux", "darwin", "windows")
    for arch in ("amd64", "arm64")
}
ASSETS = (*TARGETS, "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md")


def compare(candidate, rebuilt):
    if candidate.samefile(rebuilt):
        raise ValueError("candidate and rebuild must be separate directories")
    expected = {*ASSETS, "SHA256SUMS"}
    for folder in (candidate, rebuilt):
        if {item.name for item in folder.iterdir()} != expected:
            raise ValueError("incomplete or unexpected release file set")
        for name in expected:
            path = folder / name
            if path.is_symlink() or not path.is_file():
                raise ValueError("expected a regular file for " + name)

    digests = {}
    for name in ASSETS:
        local, supplied = rebuilt / name, candidate / name
        if local.samefile(supplied):
            raise ValueError("shared file for " + name)
        data = local.read_bytes()
        if not data or supplied.stat().st_size != len(data) or supplied.read_bytes() != data:
            raise ValueError("different bytes for " + name)
        digests[name] = hashlib.sha256(data).hexdigest()
    manifest = "".join(f"{digest}  {name}\n" for name, digest in digests.items()).encode()
    for folder in (candidate, rebuilt):
        path = folder / "SHA256SUMS"
        if path.stat().st_size != len(manifest) or path.read_bytes() != manifest:
            raise ValueError("SHA256SUMS differs from the complete rebuilt manifest")
    return digests


def inventory(name, digest, info, revision, compiler, version, sums):
    system, arch = TARGETS[name]
    settings = {item["Key"]: item["Value"] for item in info["Settings"]}
    required = {"vcs": "git", "vcs.revision": revision, "vcs.modified": "false",
                "GOOS": system, "GOARCH": arch, "CGO_ENABLED": "0", "-trimpath": "true"}
    if (info["Path"] != "github.com/blisspixel/fitr/cmd/fitr" or info["GoVersion"] != compiler
            or len(settings) != len(info["Settings"]) or not required.items() <= settings.items()):
        raise ValueError("wrong build identity for " + name)

    components = []
    for dep in info["Deps"]:
        module, release, checksum = dep["Path"], dep["Version"], dep["Sum"]
        if "Replace" in dep or not checksum.startswith("h1:") or f"{module} {release} {checksum}" not in sums:
            raise ValueError("unverified Go module in " + name)
        components.append({
            "type": "library", "name": module, "version": release,
            "purl": f"pkg:golang/{module}@{release}",
            "properties": [{"name": "go:sum", "value": checksum}],
        })
    if not components:
        raise ValueError("missing module information in " + name)

    properties = {"go:version": compiler, "go:os": system, "go:arch": arch,
                  "fitr:revision": revision, "fitr:asset": name}
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
        "metadata": {"component": {
            "type": "application", "name": "fitr", "version": version,
            "hashes": [{"alg": "SHA-256", "content": digest}],
            "properties": [{"name": key, "value": value} for key, value in properties.items()],
        }},
        "components": components,
    }


def verify(candidate, output):
    rebuilt = Path("dist")
    digests = compare(candidate, rebuilt)
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    compiler, = ["go" + line.split()[1] for line in Path("go.mod").read_text().splitlines()
                 if line.startswith("go ")]
    version = Path("internal/buildinfo/version.txt").read_text().strip()
    sums = set(Path("go.sum").read_text().splitlines())
    reports = {}
    for name in TARGETS:
        # Read only the verified local image with the Go toolchain.
        info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", rebuilt / name]))
        reports[name] = inventory(name, digests[name], info, revision, compiler, version, sums)

    output.mkdir()
    for name, report in reports.items():
        (output / (name + ".cdx.json")).write_bytes((json.dumps(report, indent=2) + "\n").encode())
        print(f"{digests[name]}  {name}")
    print(f"Verified all six binaries, notices and SHA256SUMS at {revision}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("candidate", type=Path, help="separately downloaded artifacts")
    parser.add_argument("output", type=Path, help="new directory for the six CycloneDX inventories")
    args = parser.parse_args()
    try:
        verify(args.candidate, args.output)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as exc:
        sys.exit(f"release verification failed: {exc}")
