#!/bin/sh
set -eu

REPO="xinx1n/agys"
BINARY="agys"
INSTALL_DIR="${AGYS_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${AGYS_VERSION:-}"

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "error: required command '$1' not found" >&2
		exit 1
	fi
}

need_cmd curl
need_cmd tar

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
	darwin|linux) ;;
	*)
		echo "error: unsupported OS '$OS' (supported: darwin, linux)" >&2
		exit 1
		;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
	x86_64|amd64) ARCH="amd64" ;;
	arm64|aarch64) ARCH="arm64" ;;
	*)
		echo "error: unsupported architecture '$ARCH' (supported: amd64, arm64)" >&2
		exit 1
		;;
esac

if [ -z "$VERSION" ]; then
	VERSION="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
	if [ -z "$VERSION" ]; then
		echo "error: failed to resolve latest release tag from GitHub" >&2
		exit 1
	fi
fi

VERSION_NO_V="${VERSION#v}"
ARCHIVE="${BINARY}_${VERSION_NO_V}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/$REPO/releases/download/$VERSION"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

echo "Downloading $BINARY $VERSION ($OS/$ARCH)..."
curl -fsSL "$BASE_URL/$ARCHIVE" -o "$TMP_DIR/$ARCHIVE"
curl -fsSL "$BASE_URL/checksums.txt" -o "$TMP_DIR/checksums.txt"

EXPECTED="$(grep " $ARCHIVE\$" "$TMP_DIR/checksums.txt" | awk '{print $1}')"
if [ -z "$EXPECTED" ]; then
	echo "error: checksum not found for $ARCHIVE" >&2
	exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
	ACTUAL="$(sha256sum "$TMP_DIR/$ARCHIVE" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
	ACTUAL="$(shasum -a 256 "$TMP_DIR/$ARCHIVE" | awk '{print $1}')"
else
	echo "error: neither sha256sum nor shasum found for SHA256 verification" >&2
	exit 1
fi

if [ "$EXPECTED" != "$ACTUAL" ]; then
	echo "error: checksum mismatch for $ARCHIVE" >&2
	echo "  expected: $EXPECTED" >&2
	echo "  actual:   $ACTUAL" >&2
	exit 1
fi

tar -xzf "$TMP_DIR/$ARCHIVE" -C "$TMP_DIR"
mkdir -p "$INSTALL_DIR"
install -m 755 "$TMP_DIR/$BINARY" "$INSTALL_DIR/$BINARY"

echo "Installed $BINARY to $INSTALL_DIR/$BINARY"
"$INSTALL_DIR/$BINARY" --version || true

case ":$PATH:" in
	*":$INSTALL_DIR:"*) ;;
	*)
		echo ""
		echo "Note: $INSTALL_DIR is not in your PATH. Add it to your shell rc:"
		echo "  export PATH=\"$INSTALL_DIR:\$PATH\""
		;;
esac
