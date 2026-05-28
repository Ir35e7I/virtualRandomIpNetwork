#!/usr/bin/env bash
set -euo pipefail

# VRIN — Virtual Random IP Network Installer
# This script installs VRIN and its dependencies.

BOLD="\033[1m"
GREEN="\033[32m"
YELLOW="\033[33m"
RED="\033[31m"
RESET="\033[0m"
BLUE="\033[34m"

echo -e "${BLUE}╔══════════════════════════════════════════╗${RESET}"
echo -e "${BLUE}║  ${BOLD}VRIN — Virtual Random IP Network${RESET}${BLUE}      ║${RESET}"
echo -e "${BLUE}║  ${BOLD}Installer${RESET}${BLUE}                                  ║${RESET}"
echo -e "${BLUE}╚══════════════════════════════════════════╝${RESET}"
echo ""

# Detect OS
OS="$(uname -s)"
ARCH="$(uname -m)"

echo -e "${BOLD}System:${RESET} $OS $ARCH"
echo ""

# Check Go
if ! command -v go &>/dev/null; then
    echo -e "${RED}Error: Go is not installed.${RESET}"
    echo "Install Go from https://go.dev/dl/ and try again."
    exit 1
fi
echo -e "${GREEN}✓${RESET} Go $(go version | grep -oP 'go\S+')"

# Check git
if ! command -v git &>/dev/null; then
    echo -e "${YELLOW}Warning: git is not installed.${RESET}"
fi

# Check ProtonVPN CLI
if ! command -v protonvpn-cli &>/dev/null; then
    echo -e "${YELLOW}⚠ ProtonVPN CLI not found.${RESET}"
    echo "  Install it from: https://protonvpn.com/support/linux-vpn-tool/"
    echo "  Or via your package manager."
    echo ""
fi

# Build VRIN
echo -e "${BOLD}Building VRIN...${RESET}"
PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$PROJECT_DIR"

go build -o vrin ./cmd/vrin/
echo -e "${GREEN}✓${RESET} VRIN built successfully"

# Install to GOPATH or /usr/local/bin
INSTALL_DIR="${VRIN_INSTALL_DIR:-/usr/local/bin}"
if [ ! -w "$INSTALL_DIR" ]; then
    echo -e "${YELLOW}⚠ Cannot write to $INSTALL_DIR${RESET}"
    echo "  Installing to current directory instead."
    echo ""
    echo -e "${BOLD}To install system-wide:${RESET}"
    echo "  sudo cp vrin /usr/local/bin/"
    echo ""
    echo -e "${BOLD}To run:${RESET}"
    echo "  ./vrin --help"
    exit 0
fi

cp vrin "$INSTALL_DIR/"
echo -e "${GREEN}✓${RESET} Installed to $INSTALL_DIR/vrin"

# Create default config
echo ""
echo -e "${BOLD}Creating default configuration...${RESET}"
"$INSTALL_DIR/vrin" config init 2>/dev/null || true

echo ""
echo -e "${GREEN}${BOLD}Installation complete!${RESET}"
echo ""
echo -e "${BOLD}Quick start:${RESET}"
echo "  vrin config show        # View configuration"
echo "  sudo vrin start         # Start the virtual network (needs root for TUN/NAT)"
echo "  vrin status             # Check status"
echo "  vrin rotate             # Force IP rotation"
echo "  vrin stop               # Stop everything"
echo ""
