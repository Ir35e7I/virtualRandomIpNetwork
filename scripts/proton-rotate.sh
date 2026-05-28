#!/usr/bin/env bash
# =============================================================================
# ProtonVPN IP Rotation Script
# =============================================================================
# This is a standalone script that rotates your ProtonVPN IP address.
# It can be used independently or as a supplement to the VRIN tool.
#
# Usage:
#   ./proton-rotate.sh                    # Single rotation
#   ./proton-rotate.sh --loop 300        # Rotate every 300 seconds
#   ./proton-rotate.sh --country CH      # Connect to Swiss server
#   ./proton-rotate.sh --random          # Random server each time
#   ./proton-rotate.sh --monitor         # Monitor IP changes
# =============================================================================

set -euo pipefail

# Configuration
INTERVAL=600          # Default: 10 minutes
RANDOM_SERVER=false
COUNTRY=""
MONITOR=false
SINGLE=false

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color
BOLD='\033[1m'

# Help
show_help() {
    cat << EOF
${BOLD}ProtonVPN IP Rotation Script${NC}

Usage: $(basename "$0") [OPTIONS]

Options:
  -l, --loop SECONDS   Rotate IP every SECONDS (default: disable loop)
  -r, --random         Connect to a random server
  -c, --country CODE   Connect to a specific country (e.g., CH, US, NL)
  -m, --monitor        Monitor mode: watch IP and log changes
  -s, --single         Single rotation and exit
  -h, --help           Show this help message

Examples:
  $(basename "$0") --single              # One rotation
  $(basename "$0") --loop 300            # Rotate every 5 minutes
  $(basename "$0") --random --loop 600   # Random server every 10 min
  $(basename "$0") --monitor             # Watch IP changes
EOF
    exit 0
}

# Parse arguments
while [[ $# -gt 0 ]]; do
    case "$1" in
        -l|--loop)
            INTERVAL="$2"
            shift 2
            ;;
        -r|--random)
            RANDOM_SERVER=true
            shift
            ;;
        -c|--country)
            COUNTRY="$2"
            shift 2
            ;;
        -m|--monitor)
            MONITOR=true
            shift
            ;;
        -s|--single)
            SINGLE=true
            shift
            ;;
        -h|--help)
            show_help
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            show_help
            ;;
    esac
done

# Check dependencies
check_deps() {
    if ! command -v protonvpn-cli &>/dev/null && ! command -v protonvpn &>/dev/null; then
        echo -e "${RED}Error: ProtonVPN CLI not found.${NC}"
        echo "Install it from: https://protonvpn.com/support/linux-vpn-tool/"
        exit 1
    fi

    # Alias: use whichever is available
    if command -v protonvpn &>/dev/null; then
        PROTONVPN_CMD="protonvpn"
    else
        PROTONVPN_CMD="protonvpn-cli"
    fi

    if ! command -v curl &>/dev/null; then
        echo -e "${RED}Error: curl not found.${NC}"
        exit 1
    fi
}

# Get current public IP
get_public_ip() {
    curl -s --max-time 10 https://ifconfig.me 2>/dev/null || \
    curl -s --max-time 10 https://api.ipify.org 2>/dev/null || \
    echo "unknown"
}

# Connect to VPN
connect_vpn() {
    local target="$1"

    if [ -n "$target" ]; then
        echo -e "${CYAN}→ Connecting to ProtonVPN: ${target}${NC}"
        $PROTONVPN_CMD connect "$target" 2>&1
    else
        echo -e "${CYAN}→ Connecting to ProtonVPN (fastest)${NC}"
        $PROTONVPN_CMD connect 2>&1
    fi
}

# Rotate IP
rotate_ip() {
    local old_ip="$1"
    echo ""
    echo -e "${YELLOW}════════════════════════════════════════${NC}"
    echo -e "${YELLOW}  Rotating VPN IP...${NC}"
    echo -e "${YELLOW}════════════════════════════════════════${NC}"

    # Build server target
    local target=""
    if [ -n "$COUNTRY" ]; then
        target="$COUNTRY"
    fi

    if [ "$RANDOM_SERVER" = true ] && [ -n "$COUNTRY" ]; then
        target="$COUNTRY#random"
    fi

    # Disconnect
    echo -e "${CYAN}→ Disconnecting...${NC}"
    $PROTONVPN_CMD disconnect 2>&1 || true
    sleep 2

    # Connect
    connect_vpn "$target"

    # Wait for connection to stabilize
    sleep 3

    # Verify new IP
    local new_ip
    new_ip=$(get_public_ip)

    echo ""
    if [ -n "$new_ip" ] && [ "$new_ip" != "$old_ip" ]; then
        echo -e "${GREEN}✓ IP rotated successfully!${NC}"
        echo -e "  ${BOLD}Old IP:${NC} $old_ip"
        echo -e "  ${BOLD}New IP:${NC} $new_ip"
    else
        echo -e "${YELLOW}⚠ IP may not have changed${NC}"
        echo -e "  ${BOLD}Current IP:${NC} $new_ip"
    fi

    echo "$new_ip"
}

# Monitor mode
monitor_mode() {
    echo -e "${GREEN}${BOLD}Monitoring IP changes...${NC}"
    echo -e "Press Ctrl+C to stop.\n"

    local last_ip=""
    while true; do
        local current_ip
        current_ip=$(get_public_ip)
        local timestamp
        timestamp=$(date '+%Y-%m-%d %H:%M:%S')

        if [ -n "$current_ip" ] && [ "$current_ip" != "$last_ip" ] && [ -n "$last_ip" ]; then
            echo -e "[$timestamp] ${GREEN}IP changed:${NC} $last_ip → $current_ip"
        elif [ -n "$current_ip" ]; then
            echo -e "[$timestamp] IP: $current_ip"
        fi

        last_ip="$current_ip"
        sleep 10
    done
}

# =============================================================================
# Main
# =============================================================================

check_deps

echo -e "${CYAN}╔════════════════════════════════════════╗${NC}"
echo -e "${CYAN}║  ProtonVPN IP Rotation Script${NC}         ║"
echo -e "${CYAN}╚════════════════════════════════════════╝${NC}"
echo ""

# Single rotation
if [ "$SINGLE" = true ]; then
    current_ip=$(get_public_ip)
    echo -e "Current IP: ${BOLD}$current_ip${NC}"
    rotate_ip "$current_ip" > /dev/null
    exit 0
fi

# Monitor mode
if [ "$MONITOR" = true ]; then
    monitor_mode
    exit 0
fi

# Loop mode (default if --loop specified)
echo -e "Rotation interval: ${BOLD}${INTERVAL}s${NC}"
if [ "$RANDOM_SERVER" = true ]; then
    echo -e "Server selection: ${BOLD}random${NC}"
fi
if [ -n "$COUNTRY" ]; then
    echo -e "Country:          ${BOLD}$COUNTRY${NC}"
fi
echo ""

# Ensure initial connection
echo -e "${CYAN}→ Checking initial connection...${NC}"
status_output=$(protonvpn-cli status 2>&1 || true)
if ! echo "$status_output" | grep -qi "connected"; then
    echo -e "${YELLOW}⚠ Not connected. Establishing initial connection...${NC}"
    connect_vpn "$COUNTRY"
    sleep 3
fi

current_ip=$(get_public_ip)
echo -e "Initial IP: ${BOLD}$current_ip${NC}"
echo -e "${GREEN}✓ Starting rotation loop...${NC}"

rotation_count=0
while true; do
    sleep "$INTERVAL"
    rotation_count=$((rotation_count + 1))

    echo ""
    echo -e "${CYAN}[Rotation #$rotation_count]${NC}"

    new_ip=$(rotate_ip "$current_ip")
    current_ip="$new_ip"
done
