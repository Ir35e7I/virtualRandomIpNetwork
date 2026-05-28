// Package vpn provides VPN provider integration for IP rotation.
package vpn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
)

// ProtonVPNClient wraps the ProtonVPN CLI for connection management.
type ProtonVPNClient struct {
	cliPath    string
	killSwitch bool
}

// ProtonVPNStatus represents the current VPN connection status.
type ProtonVPNStatus struct {
	Connected bool   `json:"connected"`
	Server    string `json:"server,omitempty"`
	Country   string `json:"country,omitempty"`
	IP        string `json:"ip,omitempty"`
}

// NewProtonVPN creates a new ProtonVPN CLI client.
func NewProtonVPN(killSwitch bool) *ProtonVPNClient {
	// Find the protonvpn-cli binary
	path, err := exec.LookPath("protonvpn-cli")
	if err != nil {
		// Try alternative names
		path, err = exec.LookPath("protonvpn")
		if err != nil {
			slog.Warn("ProtonVPN CLI not found in PATH. Install it from https://protonvpn.com/support/linux-vpn-tool/")
			path = "protonvpn-cli" // Will fail gracefully later
		}
	}

	return &ProtonVPNClient{
		cliPath:    path,
		killSwitch: killSwitch,
	}
}

// Connect establishes a VPN connection. If server is empty, connects to the fastest server.
func (p *ProtonVPNClient) Connect(server string) error {
	slog.Info("Connecting to ProtonVPN", "server", server)

	args := []string{"connect"}
	if server != "" {
		args = append(args, server)
	}

	output, err := p.runCommand(args)
	if err != nil {
		return fmt.Errorf("connecting to ProtonVPN: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Connected to ProtonVPN", "server", server)
	return nil
}

// Disconnect terminates the VPN connection.
func (p *ProtonVPNClient) Disconnect() error {
	slog.Info("Disconnecting from ProtonVPN")

	output, err := p.runCommand([]string{"disconnect"})
	if err != nil {
		return fmt.Errorf("disconnecting from ProtonVPN: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Disconnected from ProtonVPN")
	return nil
}

// Status returns the current connection status.
func (p *ProtonVPNClient) Status() (*ProtonVPNStatus, error) {
	output, err := p.runCommand([]string{"status", "--json"})
	if err != nil {
		// Fall back to non-JSON output parsing
		output, err = p.runCommand([]string{"status"})
		if err != nil {
			return &ProtonVPNStatus{Connected: false}, nil
		}
		return p.parseStatusText(output), nil
	}

	return p.parseStatusJSON(output)
}

// Reconnect disconnects and reconnects to rotate the IP.
func (p *ProtonVPNClient) Reconnect(server string) error {
	if err := p.Disconnect(); err != nil {
		slog.Warn("Error disconnecting before reconnect", "error", err)
	}

	return p.Connect(server)
}

// EnableKillSwitch enables the ProtonVPN kill switch.
func (p *ProtonVPNClient) EnableKillSwitch() error {
	if !p.killSwitch {
		return nil
	}

	slog.Info("Enabling ProtonVPN kill switch")
	_, err := p.runCommand([]string{"ks", "--on"})
	if err != nil {
		return fmt.Errorf("enabling kill switch: %w", err)
	}
	return nil
}

// DisableKillSwitch disables the ProtonVPN kill switch.
func (p *ProtonVPNClient) DisableKillSwitch() error {
	_, err := p.runCommand([]string{"ks", "--off"})
	return err
}

// ListServers returns a list of available server names.
func (p *ProtonVPNClient) ListServers() ([]string, error) {
	output, err := p.runCommand([]string{"server-list"})
	if err != nil {
		return nil, fmt.Errorf("listing servers: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	var servers []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "*") {
			servers = append(servers, line)
		}
	}

	return servers, nil
}

func (p *ProtonVPNClient) runCommand(args []string) ([]byte, error) {
	cmd := exec.Command(p.cliPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return stderr.Bytes(), fmt.Errorf("%w: %s", err, stderr.String())
	}

	return stdout.Bytes(), nil
}

func (p *ProtonVPNClient) parseStatusJSON(data []byte) (*ProtonVPNStatus, error) {
	var status ProtonVPNStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, fmt.Errorf("parsing status JSON: %w", err)
	}
	status.Connected = strings.Contains(strings.ToLower(string(data)), "connected")
	return &status, nil
}

func (p *ProtonVPNClient) parseStatusText(data []byte) *ProtonVPNStatus {
	status := &ProtonVPNStatus{}
	text := string(data)

	// Check for connection status more carefully
	lower := strings.ToLower(text)
	status.Connected = strings.Contains(lower, "connected: yes") ||
		strings.Contains(lower, "status: connected") ||
		strings.Contains(lower, "\"connected\":true")

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Server:") {
			status.Server = strings.TrimSpace(strings.TrimPrefix(line, "Server:"))
		} else if strings.HasPrefix(line, "Country:") {
			status.Country = strings.TrimSpace(strings.TrimPrefix(line, "Country:"))
		} else if strings.HasPrefix(line, "IP:") || strings.HasPrefix(line, "IP Address:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				status.IP = strings.TrimSpace(parts[1])
			}
		}
	}

	return status
}
