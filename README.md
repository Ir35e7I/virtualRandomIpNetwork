# VRIN — Virtual Random IP Network

> **Create a virtual network interface with DHCP, route traffic through ProtonVPN, and automatically rotate your public IP.**

[![CI](https://github.com/Ir35e7I/virtualRandomIpNetwork/actions/workflows/ci.yml/badge.svg)](https://github.com/Ir35e7I/virtualRandomIpNetwork/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Ir35e7I/virtualRandomIpNetwork?logo=github)](https://github.com/Ir35e7I/virtualRandomIpNetwork/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/Ir35e7I/virtualRandomIpNetwork)](https://goreportcard.com/report/github.com/Ir35e7I/virtualRandomIpNetwork)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Ir35e7I/virtualRandomIpNetwork)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macOS%20%7C%20windows-blue)](#-installation)
[![Tests](https://img.shields.io/badge/tests-22%20passing-brightgreen)](#-testing)

---

## 🚀 Features

- **Virtual Network Interface** — Creates a TUN interface (e.g., `vrin0`) with its own subnet
- **DHCP Server** — Built-in DHCP server assigns IPs to clients on the virtual network
- **ProtonVPN Integration** — Connects through ProtonVPN for privacy
- **Automatic IP Rotation** — Periodically changes your public IP by reconnecting to different VPN servers
- **Kill Switch** — Prevents IP leaks during rotation
- **Health Monitoring** — Verifies connectivity and IP changes
- **Cross-Platform** — Linux, macOS, and Windows support
- **Minimal Dependencies** — Single Go binary, no heavy frameworks
- **SBOM** — Software Bill of Materials included in every release
- **Homebrew** — Install via Homebrew on macOS

## 📋 Prerequisites

- **Go 1.25+** for building from source
- **ProtonVPN CLI** ([Install Guide](https://protonvpn.com/support/linux-vpn-tool/))
- **Root/Admin access** — Required for creating TUN interfaces and configuring NAT

## 🔧 Installation

### Quick Install (Go)

```bash
go install github.com/Ir35e7I/virtualRandomIpNetwork/cmd/vrin@latest
```

### From Source

```bash
git clone https://github.com/Ir35e7I/virtualRandomIpNetwork.git
cd virtualRandomIpNetwork
make build
sudo cp build/vrin /usr/local/bin/
```

### Homebrew (macOS)

```bash
brew tap Ir35e7I/homebrew-tap
brew install vrin
```

### Download Binary

Download the latest binary for your platform from the [Releases page](https://github.com/Ir35e7I/virtualRandomIpNetwork/releases).

## 🎮 Usage

### Start the Virtual Network

```bash
sudo vrin start
```

This will:
1. Create a TUN interface (`vrin0`) on subnet `10.200.0.0/24`
2. Start a DHCP server on the virtual network
3. Connect to ProtonVPN
4. Begin automatic IP rotation (every 5 minutes by default)
5. Monitor IP changes

### Stop

```bash
sudo vrin stop
```

### Check Status

```bash
vrin status
```

### Force IP Rotation

```bash
vrin rotate
```

### Configuration

```bash
# Initialize default config
vrin config init

# View current config
vrin config show
```

Configuration file: `~/.vrin/config.yaml`

```yaml
network:
  subnet: "10.200.0.0/24"
  interface_name: "vrin0"
  gateway_ip: "10.200.0.1"
  dhcp_range:
    start: "10.200.0.10"
    end: "10.200.0.100"
  lease_duration: 24h
  dns_servers:
    - "1.1.1.1"
    - "9.9.9.9"

vpn:
  provider: "protonvpn"
  kill_switch: true
  rotation:
    enabled: true
    interval: 5m
    random_server: true
    countries: []

health:
  check_interval: 60s
  verify_url: "https://ifconfig.me"
  timeout: 10s
```

## 🔄 IP Rotation Script

For a standalone rotation script (without the Go binary):

```bash
chmod +x scripts/proton-rotate.sh
./scripts/proton-rotate.sh --loop 300 --random
```

Options:
- `--single` — One rotation
- `--loop SECONDS` — Rotate every N seconds
- `--random` — Connect to a random server
- `--country CODE` — Connect to a specific country
- `--monitor` — Watch IP changes

## 🏗 Architecture

```
┌─────────────────────────────────────────────────────┐
│                     VRIN CLI                         │
├─────────────────────────────────────────────────────┤
│  ┌──────────┐  ┌──────────┐  ┌───────────────┐     │
│  │ Network   │  │   VPN    │  │   Health      │     │
│  ├──────────┤  ├──────────┤  ├───────────────┤     │
│  │ • TUN    │  │ • Proton │  │ • IP Check    │     │
│  │ • DHCP   │  │ • Rotate │  │ • Monitor     │     │
│  │ • NAT    │  │ • Kill   │  │ • Alerts      │     │
│  └──────────┘  └──────────┘  └───────────────┘     │
├─────────────────────────────────────────────────────┤
│                  Config (YAML)                       │
├─────────────────────────────────────────────────────┤
│            Interfaces (testable with mocks)          │
└─────────────────────────────────────────────────────┘
```

## 🧪 Testing

```bash
make test          # Run all tests
make test-v        # Verbose tests
make test-race     # Tests with race detector
make test-coverage # Coverage report
make build-all     # Build for all platforms
make lint          # Run golangci-lint
```

Full testing guide: [docs/TESTING.md](docs/TESTING.md)

## 📦 Project Structure

```
virtualRandomIpNetwork/
├── cmd/
│   ├── vrin/              # CLI entry point
│   ├── root.go            # CLI commands + App struct
│   ├── interfaces.go      # Interfaces for testability
│   ├── cmd_test.go        # Unit tests
│   └── cmd_integration_test.go  # Integration tests with mocks
├── internal/
│   ├── config/            # Configuration management
│   ├── network/           # TUN interface, DHCP, routing
│   ├── vpn/               # ProtonVPN wrapper, IP rotation
│   └── health/            # Connectivity verification
├── scripts/               # Shell scripts (install, rotation)
├── docs/                  # Documentation
├── .github/workflows/     # CI/CD + Release pipelines
├── .goreleaser.yaml       # GoReleaser configuration
├── Makefile               # Build system
└── README.md              # This file
```

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## 📄 License

MIT License — see [LICENSE](LICENSE) for details.

## ⚠️ Disclaimer

This tool is for educational and privacy purposes. Automated VPN reconnection may be subject to ProtonVPN's Terms of Service. Use responsibly and respect the terms of your VPN provider.

---

<p align="center">
  Made with ❤️ for privacy and network experimentation
  <br>
  <a href="https://github.com/Ir35e7I/virtualRandomIpNetwork/issues">Report Bug</a> ·
  <a href="https://github.com/Ir35e7I/virtualRandomIpNetwork/issues">Request Feature</a>
</p>
