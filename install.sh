#!/usr/bin/env sh
# fitr installer.
#
#   curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
#
# Downloads one static binary for your platform. No interpreter, no package
# manager, no virtualenv. Set FITR_VERSION to pin, FITR_BIN to relocate.
# FITR_NO_VERIFY=1 explicitly skips the manifest check only.
set -eu

REPO="blisspixel/fitr"
VERSION="${FITR_VERSION:-latest}"
RELEASE_BASE_URL="${FITR_RELEASE_BASE_URL:-}"

err() {
  echo "error: $1" >&2
  [ -n "${2:-}" ] && echo " note: $2" >&2
  [ -n "${3:-}" ] && echo " hint: $3" >&2
  exit 1
}

have() { command -v "$1" >/dev/null 2>&1; }

download() {
  _url=$1
  _dest=$2
  if have curl; then
    curl -fsSL "$_url" -o "$_dest"
  elif have wget; then
    wget -qO "$_dest" "$_url"
  else
    return 1
  fi
}

checksum() {
  _file=$1
  if have sha256sum; then
    sha256sum "$_file" | awk '{print $1}'
  elif have shasum; then
    shasum -a 256 "$_file" | awk '{print $1}'
  else
    echo ""
  fi
}

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *) err "unsupported architecture $arch" "fitr ships amd64 and arm64 builds" ;;
esac

bin="fitr"
default_bin="$HOME/.local/bin"
case "$os" in
  linux)
    asset="fitr-linux-$arch"
    ;;
  darwin)
    asset="fitr-darwin-$arch"
    ;;
  mingw*|msys*|cygwin*)
    os="windows"
    bin="fitr.exe"
    asset="fitr-windows-$arch.exe"
    if [ -n "${LOCALAPPDATA:-}" ]; then
      default_bin="$LOCALAPPDATA/fitr"
    fi
    ;;
  *)
    err "unsupported OS $os" \
      "fitr ships linux, macOS, and Windows builds" \
      "on Windows PowerShell: irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex"
    ;;
esac

# Keep the holds in issue 151 independent of release channel and mirror.
hold_hint="keep Defender enabled and see https://github.com/blisspixel/fitr/issues/151"
case "$os/$arch/${VERSION#v}" in
  windows/amd64/0.11.13|windows/amd64/0.11.34)
    err "Windows release hold" "installation of $VERSION for amd64 is suspended" "$hold_hint"
    ;;
esac

BIN_DIR="${FITR_BIN:-$default_bin}"

if [ -n "$RELEASE_BASE_URL" ]; then
  RELEASE_BASE_URL=${RELEASE_BASE_URL%/}
  url="$RELEASE_BASE_URL/$asset"
  sum_url="$RELEASE_BASE_URL/SHA256SUMS"
elif [ "$VERSION" = "latest" ]; then
  url="https://github.com/$REPO/releases/latest/download/$asset"
  sum_url="https://github.com/$REPO/releases/latest/download/SHA256SUMS"
else
  case "$VERSION" in
    v*) ;;
    *) VERSION="v$VERSION" ;;
  esac
  url="https://github.com/$REPO/releases/download/$VERSION/$asset"
  sum_url="https://github.com/$REPO/releases/download/$VERSION/SHA256SUMS"
fi

echo "  installing fitr ($os/$arch) -> $BIN_DIR"
mkdir -p "$BIN_DIR"
tmp=$(mktemp "$BIN_DIR/.fitr-install.XXXXXX")
trap 'rm -f "$tmp" "$tmp.sums"' EXIT

got_binary=0
set +e
download "$url" "$tmp"
dl=$?
set -e
if [ "$dl" -eq 0 ]; then
  # A GitHub 404 page is HTML and tiny; a real binary is several megabytes.
  size=$(wc -c < "$tmp" | tr -d ' ')
  if [ "$size" -ge 1000000 ]; then
    got_binary=1
  fi
fi

if [ "$got_binary" -eq 1 ]; then
  if [ "$os" = windows ] || [ "${FITR_NO_VERIFY:-}" != "1" ]; then
    got=$(checksum "$tmp" | tr '[:upper:]' '[:lower:]')
    case "$got" in
      ced17a8f95b2fcb5474d53bf3d3ef4ea47fa4d302a3185739f10ac2dd011ae0e|d312dbbffb41f1efdb9e64f39bbe0a63b1abe96fcd49b6d1f40fe08bc73f8e9b)
        err "Windows release hold" "this download matches a suspended executable" "$hold_hint"
        ;;
    esac
    printf '%s\n' "$got" | grep -Eq '^[0-9a-f]{64}$' || \
      err "cannot verify the download" "no valid SHA-256 for the downloaded file" "check sha256sum or shasum"
  fi
  if [ "${FITR_NO_VERIFY:-}" != "1" ]; then
    set +e
    download "$sum_url" "$tmp.sums"
    sums_ok=$?
    set -e
    if [ "$sums_ok" -ne 0 ]; then
      err "cannot verify the download" "could not fetch $sum_url" \
        "check the release, or set FITR_NO_VERIFY=1 to accept the risk explicitly"
    fi
    expected=$(
      awk -v asset="$asset" '
        {
          file = $2
          sub(/^\*/, "", file)
          if (file == asset) {
            count++
            digest = tolower($1)
          }
        }
        END {
          if (count != 1) exit 1
          print digest
        }
      ' "$tmp.sums"
    ) || err "invalid checksum manifest" "need exactly one entry for $asset" \
      "verify the release assets and re-run the installer"
    if ! printf '%s\n' "$expected" | grep -Eq '^[0-9a-f]{64}$'; then
      err "invalid checksum manifest" "the $asset digest is not SHA-256" \
        "verify the release assets and re-run the installer"
    fi
    if [ "$got" != "$expected" ]; then
      err "checksum mismatch for $asset" "expected $expected; got $got" \
        "the download may be corrupt; re-run the installer"
    fi
    echo "  verified: sha256 $got"
  else
    echo " note: checksum verification disabled by FITR_NO_VERIFY=1" >&2
  fi
  chmod +x "$tmp"
  mv "$tmp" "$BIN_DIR/$bin"
  trap 'rm -f "$tmp.sums"' EXIT
# A Git tag can remain available after a release leaves the stable channel.
elif [ "${FITR_REQUIRE_BINARY:-}" = "1" ] || [ "$VERSION" = latest ] || [ -n "$RELEASE_BASE_URL" ]; then
  err "could not fetch the required release binary" "$url" \
    "verify the candidate assets and checksum manifest"
elif have go; then
  rm -f "$tmp"
  gover=$VERSION
  echo "  no release binary; building with Go -> $BIN_DIR"
  GOBIN="$BIN_DIR" go install "github.com/$REPO/cmd/fitr@$gover" || \
    err "go install failed" "needs Go 1.27.5+" "git clone https://github.com/$REPO && cd fitr && make install"
else
  err "could not fetch a binary" "$url" \
    "install curl (or Go 1.27.5+), or clone and 'make install'"
fi

if ! installed_ver=$("$BIN_DIR/$bin" version) ||
    ! printf '%s\n' "$installed_ver" | awk 'NR != 1 || !/^fitr [^[:space:]]+$/ { bad = 1 } END { exit (bad || NR != 1) }'; then
  err "could not verify installed fitr" "$BIN_DIR/$bin version failed" \
    "check the installation and local protection history"
fi
echo "  installed: $BIN_DIR/$bin"
echo "  verified execution: $installed_ver"

if [ "${FITR_NO_PATH:-}" != "1" ]; then
  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *)
      profile_file=""
      if [ -f "$HOME/.zshrc" ]; then
        profile_file="$HOME/.zshrc"
      elif [ -f "$HOME/.bashrc" ]; then
        profile_file="$HOME/.bashrc"
      elif [ -f "$HOME/.bash_profile" ]; then
        profile_file="$HOME/.bash_profile"
      elif [ -f "$HOME/.profile" ]; then
        profile_file="$HOME/.profile"
      fi
      if [ -n "$profile_file" ] && [ -w "$profile_file" ]; then
        printf '\nexport PATH="%s:$PATH"\n' "$BIN_DIR" >> "$profile_file"
        echo "  added $BIN_DIR to $profile_file"
      else
        echo " hint: $BIN_DIR is not on your PATH; add it to your shell profile"
        echo "       echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.profile"
      fi
      ;;
  esac
fi

if have ollama; then
  echo "  runtime: found ollama on PATH"
fi

echo
echo "  next:  fitr                        # hardware and reachable runtime"
echo "         fitr advise <model>         # does this quant fit"
echo "         fitr run <model>            # measure it on this machine"
