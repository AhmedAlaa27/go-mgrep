#!/bin/sh
# Install mgrep from this clone (Linux).
#
#   ./install.sh               install to ~/.local/bin (override with MGREP_INSTALL_DIR)
#   ./install.sh --uninstall   remove it
#
# Builds from source when Go is installed (nothing is downloaded). Otherwise downloads
# the prebuilt binary for the checked-out release tag and verifies its SHA-256 checksum.
set -eu

REPO="AhmedAlaa27/go-mgrep"
BIN_DIR="${MGREP_INSTALL_DIR:-$HOME/.local/bin}"
BIN="$BIN_DIR/mgrep"

cd "$(dirname "$0")"

if [ "${1:-}" = "--uninstall" ]; then
	rm -f "$BIN"
	echo "Removed $BIN"
	exit 0
fi

# --- 1. Update check: compare the checked-out tag with the newest tag on origin. ---
# git ls-remote only needs git (already installed to clone), not the GitHub API.
current=$(git describe --tags --abbrev=0 2>/dev/null || true)
latest=$(git ls-remote --tags --refs --sort=-v:refname origin 'v*' 2>/dev/null | head -n 1 | sed 's|.*refs/tags/||' || true)

# sort -V orders version strings numerically (v0.10.0 after v0.9.0).
if [ -n "$latest" ] && [ -z "${MGREP_SKIP_UPDATE_PROMPT:-}" ] &&
	[ "$(printf '%s\n%s\n' "${current:-v0.0.0}" "$latest" | sort -V | tail -n 1)" != "${current:-v0.0.0}" ]; then
	echo "A newer version is available: $latest (this clone: ${current:-untagged})"
	printf 'Update now with git pull? [y/N] '
	read -r answer || answer=""
	case "$answer" in
	[yY]*)
		git pull --ff-only
		# Re-run the (possibly updated) script once; the variable stops a second prompt.
		MGREP_SKIP_UPDATE_PROMPT=1 exec ./install.sh
		;;
	esac
fi

# --- 2. Get a binary: build from source, or download the release binary. ---
version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
mkdir -p "$BIN_DIR"

fetch() { # fetch URL FILE
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		echo "Need curl or wget to download mgrep." >&2
		exit 1
	fi
}

download() {
	if [ -z "$current" ]; then
		echo "Go is not installed and no release tag is checked out, so there is nothing to download." >&2
		echo "Install Go (https://go.dev/dl) or check out a release tag (git checkout vX.Y.Z)." >&2
		exit 1
	fi
	case "$(uname -s)/$(uname -m)" in
	Linux/x86_64 | Linux/amd64) asset="mgrep-linux-amd64" ;;
	*)
		echo "No prebuilt binary for $(uname -s)/$(uname -m). Install Go (https://go.dev/dl) and re-run." >&2
		exit 1
		;;
	esac
	url="https://github.com/$REPO/releases/download/$current"
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	echo "Downloading mgrep $current ($asset)..."
	fetch "$url/$asset" "$tmp/$asset"
	fetch "$url/checksums.txt" "$tmp/checksums.txt"
	# Refuse to install a binary whose hash doesn't match the published checksum.
	(cd "$tmp" && grep " $asset\$" checksums.txt | sha256sum -c --quiet -)
	install -m 755 "$tmp/$asset" "$BIN"
}

if command -v go >/dev/null 2>&1; then
	echo "Building mgrep $version from source with $(go version | cut -d' ' -f3)..."
	if ! CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$version" -o "$BIN" ./mgrep; then
		echo "Build failed, falling back to the prebuilt binary." >&2
		download
	fi
else
	download
fi

# --- 3. Make sure it can be found. ---
case ":$PATH:" in
*":$BIN_DIR:"*) ;;
*)
	echo "Note: $BIN_DIR is not in your PATH. Add this line to ~/.bashrc or ~/.zshrc:"
	echo "  export PATH=\"$BIN_DIR:\$PATH\""
	;;
esac
echo "Installed $("$BIN" -version) to $BIN"
