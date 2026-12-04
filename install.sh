#!/usr/bin/env bash
# Salarvand NetDoctor installer. Downloads a release archive and verifies its
# SHA-256 checksum before installing the static binary.
set -Eeuo pipefail
export LC_ALL=C

REPO="Salarvand-Education/Salarvand-NetDoctor"
VERSION=""
PREFIX=""
TMP_DIR=""

usage() {
    cat <<'EOF'
Usage: install.sh [--version vX.Y.Z] [--prefix DIRECTORY]

Installs the latest Salarvand NetDoctor release for Linux.
If no prefix is supplied, /usr/local/bin is used when writable (or via sudo);
otherwise the binary is installed to ~/.local/bin.
EOF
}

cleanup() {
    [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]] && rm -rf "$TMP_DIR"
}
trap cleanup EXIT

while [[ $# -gt 0 ]]; do
    case "$1" in
        --version)
            [[ $# -ge 2 ]] || { echo "--version requires a value" >&2; exit 2; }
            VERSION="$2"
            shift 2
            ;;
        --prefix)
            [[ $# -ge 2 ]] || { echo "--prefix requires a directory" >&2; exit 2; }
            PREFIX="$2"
            shift 2
            ;;
        --help|-h)
            usage
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage
            exit 2
            ;;
    esac
done

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "This installer currently supports Linux only." >&2
    exit 1
fi

case "$(uname -m)" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    armv7l|armv7) ARCH="arm" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

for command in tar sha256sum; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "Required command not found: $command" >&2
        exit 1
    fi
done

download() {
    local url="$1" destination="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL --retry 3 --retry-delay 2 "$url" -o "$destination"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$destination" "$url"
    else
        echo "curl or wget is required." >&2
        exit 1
    fi
}

if [[ -z "$VERSION" ]]; then
    TMP_DIR=$(mktemp -d)
    download "https://api.github.com/repos/$REPO/releases/latest" "$TMP_DIR/latest.json"
    VERSION=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP_DIR/latest.json" | head -n1)
    if [[ -z "$VERSION" ]]; then
        echo "Could not determine the latest release." >&2
        exit 1
    fi
fi

if [[ "$VERSION" != v* ]]; then
    VERSION="v$VERSION"
fi
ARCHIVE="netdoctor_${VERSION#v}_linux_${ARCH}.tar.gz"
BASE_URL="https://github.com/$REPO/releases/download/$VERSION"
TMP_DIR=${TMP_DIR:-$(mktemp -d)}

echo "Downloading NetDoctor $VERSION for linux/$ARCH..."
download "$BASE_URL/$ARCHIVE" "$TMP_DIR/$ARCHIVE"
download "$BASE_URL/checksums.txt" "$TMP_DIR/checksums.txt"

grep "  $ARCHIVE$" "$TMP_DIR/checksums.txt" > "$TMP_DIR/SHA256SUMS"
if [[ ! -s "$TMP_DIR/SHA256SUMS" ]]; then
    echo "Checksum entry for $ARCHIVE was not found." >&2
    exit 1
fi
(
    cd "$TMP_DIR"
    sha256sum -c SHA256SUMS
)

tar -xzf "$TMP_DIR/$ARCHIVE" -C "$TMP_DIR"
if [[ ! -x "$TMP_DIR/netdoctor" ]]; then
    echo "The release archive does not contain a netdoctor binary." >&2
    exit 1
fi

if [[ -z "$PREFIX" ]]; then
    if [[ ${EUID:-$(id -u)} -eq 0 || -w /usr/local/bin ]]; then
        PREFIX=/usr/local/bin
    elif command -v sudo >/dev/null 2>&1; then
        PREFIX=/usr/local/bin
    else
        PREFIX="$HOME/.local/bin"
    fi
fi

if [[ -w "$PREFIX" || ( ! -e "$PREFIX" && -w "$(dirname "$PREFIX")" ) ]]; then
    install -d "$PREFIX"
    install -m 0755 "$TMP_DIR/netdoctor" "$PREFIX/netdoctor"
elif command -v sudo >/dev/null 2>&1; then
    sudo install -d "$PREFIX"
    sudo install -m 0755 "$TMP_DIR/netdoctor" "$PREFIX/netdoctor"
else
    echo "Cannot write to $PREFIX. Re-run with --prefix DIRECTORY." >&2
    exit 1
fi

echo "Installed $PREFIX/netdoctor"
"$PREFIX/netdoctor" version
echo "Run: netdoctor check --lang fa"