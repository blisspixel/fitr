# Verifying a release

## Rebuild the published files

Use a clean Linux checkout with Git, GNU make, coreutils, Python 3 and
the Go toolchain in the selected tag's `go.mod`. The example also uses
the GitHub CLI. Review the source and confirm the commit you intend to
trust first. A source archive without Git history loses the version stamp.
The following example starts in a checkout of main because 0.11.33
predates the verifier. It runs build tools and reads the downloaded
executables as data.

```sh
set -eu
work=$(mktemp -d)
cp scripts/verify_release.py "$work/"
cd "$work"
git clone --branch v0.11.33 https://github.com/blisspixel/fitr.git source
gh release download v0.11.33 --repo blisspixel/fitr --dir published
cd source
test "$(git rev-parse HEAD)" = 0d670cf584d5f4b001bffb7802e874dfa219f550
export GOTOOLCHAIN=local
export GOCACHE="$work/build-cache" GOMODCACHE="$work/modules"
go mod download
go mod verify
make dist dist-checksums
python3 -I -B ../verify_release.py ../published ../inventories
```

The verifier compares all six binaries, the three notice and license
files and the complete manifest. It rejects extra files, missing targets,
symbolic links and shared binary files. It prints each verified binary
hash. On Windows, compare the Windows amd64 line with the result of
`Get-FileHash -Algorithm SHA256 -LiteralPath (Get-Command fitr.exe).Source`.
This reads the installed file without launching it.

Each `inventories/*.cdx.json` file is a [CycloneDX 1.6](https://cyclonedx.org/docs/1.6/json/)
software bill of materials for one binary. The verifier checks the Git
revision, clean build stamp, target, compiler version and build settings.
It checks each module reported by [Go build information](https://go.dev/doc/go1.25)
against `go.sum`. The Go version identifies the toolchain. Individual
standard library packages, build host software, model files and serving
runtimes are outside this inventory.

## Automated checks

CI and the tag workflow use a [separate hosted job](../.github/workflows/rebuild.yml)
with a fresh checkout and empty Go caches. It finishes building before
downloading the original candidate. Successful comparisons produce a
`release-sboms-<attempt>` workflow artifact. The tag workflow checks the
rebuilt manifest digest again before uploading to the owner draft and
compares the downloaded draft manifest with the verified one. These
inventories are separate from the ten release files.

Both jobs share the source, hosting provider and pinned toolchain.
Agreement alone cannot authenticate the publisher, rule out a compromised
toolchain or classify a Defender alert. See [Windows recovery](usage.md#windows-recovery).

## Release manifest signing plan

fitr release checksum manifests (`SHA256SUMS`) currently establish transfer
integrity rather than authenticity until the repository owner completes offline
key custody for signed releases. When release signing is enabled, fitr uses a
hybrid classical + post-quantum scheme implemented with the Go standard library
only (`crypto/ed25519` and Go 1.27 `crypto/mldsa`, FIPS 204 ML-DSA-65 in pure
mode with empty context):

- Zero added third-party dependencies in `go.mod`.
- Cgo-free cross-compilation across all six release targets (`CGO_ENABLED=0`).
- Verification requires **both** detached signatures to pass and refuses
  missing, unknown, or downgraded algorithms (`internal/manifestsig`).

## Toolchain and FIPS 140-3 Module Boundary

Go 1.27.4 documents that `crypto/mldsa` requires the Go FIPS 140-3 cryptographic
module `v1.26.0` or later when an alternate module version is selected (for
example via `GOFIPS140`). Installer and release verification builds must stay on
Go 1.27.4+ with FIPS 140-3 module `>= v1.26.0` whenever FIPS mode is enabled;
earlier FIPS module revisions do not support `crypto/mldsa` and fail closed.

## Detached Artifact Names and Size Impact

- `SHA256SUMS.ed25519.sig`: 64-byte raw Ed25519 signature (`ed25519.pub.pem`:
  32-byte raw key in PKIX PEM).
- `SHA256SUMS.mldsa65.sig`: 3,309-byte raw ML-DSA-65 signature
  (`mldsa65.pub.pem`: 1,952-byte raw key in PKIX PEM).

Public keys must be published independently of the release asset bucket so a
compromise of release storage alone cannot silently replace the verification
keys.

## Independent Verification with OpenSSL 3.5+

Both signatures can be verified independently of fitr using OpenSSL 3.5 or
newer:

```sh
openssl pkeyutl -verify -pubin -inkey ed25519.pub.pem -rawin \
  -in SHA256SUMS -sigfile SHA256SUMS.ed25519.sig

openssl pkeyutl -verify -pubin -inkey mldsa65.pub.pem -rawin \
  -in SHA256SUMS -sigfile SHA256SUMS.mldsa65.sig

sha256sum --check SHA256SUMS
```

Both `openssl pkeyutl` commands must print `Signature Verified Successfully`
before trusting `SHA256SUMS`.

## Key Custody, Rotation, and Deprecation Policy

1. **Offline custody:** The Ed25519 and ML-DSA-65 release-signing private keys
   are generated and held offline by the repository owner. They are never
   committed to the repository or stored in untrusted build runners.
2. **Independent rotation:** Key rotation publishes new versioned PKIX PEM
   public keys alongside a signed transition note before retiring older keys.
   `internal/manifestsig` implements `fitr.release.trust-bundle.v1` (`TrustBundle`),
   binding each slot's canonical `key_id` to `sha256("fitr.manifestsig.key-id.v1\x00" || Ed25519_PKIX || "\x00" || ML-DSA-65_PKIX)`,
   enforcing `active`/`next`/`deprecated`/`revoked` status, strict `[not_before, not_after]`
   windows, overlap verification during transitions, and immediate refusal of
   revoked keys even when cryptographically valid signatures remain present.
   No production trust root or signed release has been published yet.
   Historical releases remain verifiable against the keys that signed them.
3. **Algorithm deprecation:** Requiring both Ed25519 and ML-DSA-65 hedges
   against a future break in either classical elliptic curves or lattice
   assumptions. If either algorithm is deprecated in the future, a new hybrid
   pair is introduced with explicit algorithm suffixes rather than silently
   downgrading to a single signature.
