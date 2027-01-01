#!/usr/bin/env bash
set -euo pipefail

REPO="thinkes/llmray"
INSTALL_DIR="${LLMRAY_INSTALL_DIR:-$HOME/.local/bin}"
BANK_DIR="$HOME/.llmray"
PLUGIN_DIR="$HOME/.gemini/config/plugins/llmray"
INSTALL_PLUGIN=1

for arg in "$@"; do
  case "$arg" in
    --no-plugin) INSTALL_PLUGIN=0 ;;
  esac
done

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$OS" in
  darwin) OS="darwin" ;;
  linux)  OS="linux" ;;
  *) echo "Unsupported OS: $OS"; exit 1 ;;
esac
case "$ARCH" in
  arm64|aarch64) ARCH="arm64" ;;
  x86_64|amd64)  ARCH="amd64" ;;
  *) echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

ASSET="llmray-${OS}-${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/latest/download/${ASSET}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Downloading ${ASSET} (no Go toolchain required)..."
curl -fsSL "$URL" -o "${TMP}/${ASSET}"
tar -C "$TMP" -xzf "${TMP}/${ASSET}"

PKG_DIR="${TMP}/llmray-${OS}-${ARCH}"
mkdir -p "$INSTALL_DIR" "$BANK_DIR"
cp "${PKG_DIR}/llmray" "${INSTALL_DIR}/llmray"
chmod +x "${INSTALL_DIR}/llmray"
if [ -f "${PKG_DIR}/data/bank.v1.json.gz" ]; then
  cp "${PKG_DIR}/data/bank.v1.json.gz" "${BANK_DIR}/bank.v1.json.gz"
fi
echo "Installed CLI binary -> ${INSTALL_DIR}/llmray"

if [ "$INSTALL_PLUGIN" -eq 1 ]; then
  mkdir -p "$PLUGIN_DIR"
  cp -R "${PKG_DIR}/antigravity-plugin/." "${PLUGIN_DIR}/"
  chmod +x "${PLUGIN_DIR}/bin/llmray"
  echo "Installed Antigravity MCP App plugin -> ${PLUGIN_DIR}"
fi

echo ""
echo "Done! Quick commands:"
echo "  ${INSTALL_DIR}/llmray ui            # Launch local web workbench"
echo "  ${INSTALL_DIR}/llmray update-bank   # Pull latest model bank without reinstalling binary"
