#!/usr/bin/env bash
set -euo pipefail

REPO="divijg19/Pulse"
API_URL="https://api.github.com/repos/${REPO}/releases/latest"

if ! command -v curl >/dev/null 2>&1; then
  echo "error: curl is required" >&2
  exit 1
fi

latest_json="$(curl -fsSL "$API_URL" 2>/dev/null || true)"
version="$(printf '%s' "$latest_json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"

if [ -z "$version" ]; then
  # The unauthenticated API is rate-limited; the release redirect is not.
  version="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest" 2>/dev/null | sed 's#.*/tag/##')"
fi

if [ -z "$version" ]; then
  echo "error: failed to determine latest release tag from ${API_URL}" >&2
  exit 1
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch_raw="$(uname -m)"
exe_suffix=""

case "$arch_raw" in
  x86_64|amd64)
    arch="amd64"
    ;;
  arm64|aarch64)
    arch="arm64"
    ;;
  *)
    echo "error: unsupported architecture: ${arch_raw}" >&2
    exit 1
    ;;
esac

case "$os" in
  linux)
    if [ "$arch" != "amd64" ]; then
      echo "error: linux ${arch} is not published for Pulse releases" >&2
      exit 1
    fi
    suffix="linux-amd64"
    ;;
  darwin)
    if [ "$arch" = "amd64" ]; then
      suffix="mac-amd64"
    else
      suffix="mac-arm64"
    fi
    ;;
  msys*|mingw*|cygwin*|windows_nt)
    if [ "$arch" != "amd64" ]; then
      echo "error: windows ${arch} is not published for Pulse releases" >&2
      exit 1
    fi
    suffix="windows-amd64.exe"
    exe_suffix=".exe"
    ;;
  *)
    echo "error: unsupported operating system: ${os}" >&2
    exit 1
    ;;
esac

file_name="pulse-${version}-${suffix}"
download_url="https://github.com/${REPO}/releases/download/${version}/${file_name}"

# Portable across GNU and BSD mktemp (macOS requires a template).
tmp_file="$(mktemp "${TMPDIR:-/tmp}/pulse-install.XXXXXX")"
tmp_checksum="$(mktemp "${TMPDIR:-/tmp}/pulse-install-sha.XXXXXX")"
cleanup() {
  rm -f "$tmp_file" "$tmp_checksum"
}
trap cleanup EXIT

echo "Downloading ${file_name} ..."
curl -fL "$download_url" -o "$tmp_file"

# The release publishes a sha256 checksum next to every binary; verify it when
# a hashing tool is available.
if curl -fsSL "${download_url}.sha256" -o "$tmp_checksum"; then
  expected="$(awk '{print $1}' "$tmp_checksum")"
  actual=""
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$tmp_file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$tmp_file" | awk '{print $1}')"
  fi

  if [ -n "$actual" ] && [ "$actual" != "$expected" ]; then
    echo "error: checksum mismatch for ${file_name}" >&2
    echo "  expected: ${expected}" >&2
    echo "  actual:   ${actual}" >&2
    exit 1
  fi
  if [ -z "$actual" ]; then
    echo "warning: no sha256 tool found; skipping checksum verification" >&2
  fi
else
  echo "warning: checksum file unavailable; skipping verification" >&2
fi

# Always install per-user: Pulse is a personal tool, never a system package.
# XDG_BIN_HOME is honoured when set; PULSE_INSTALL_DIR overrides everything.
target_dir="${PULSE_INSTALL_DIR:-${XDG_BIN_HOME:-${HOME}/.local/bin}}"
target_path="${target_dir}/pulse${exe_suffix}"

mkdir -p "$target_dir"
if command -v install >/dev/null 2>&1; then
  install -m 0755 "$tmp_file" "$target_path"
else
  cp "$tmp_file" "$target_path"
  chmod 0755 "$target_path"
fi

echo "Installed pulse to ${target_path}"

case ":${PATH}:" in
  *":${target_dir}:"*) ;;
  *)
    echo "Note: ${target_dir} is not in PATH."
    echo "Add this to your shell profile:"
    echo "  export PATH=\"${target_dir}:\$PATH\""
    ;;
esac

echo "Run: pulse"
echo "  Opens the canonical Pulse terminal UI."
echo "Run: pulse web"
echo "  Starts the browser WebUI at http://localhost:8080."
