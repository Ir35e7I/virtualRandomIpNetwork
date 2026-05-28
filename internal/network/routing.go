package network

import (
	"fmt"
	"log/slog"
	"runtime"
	"strings"
)

// RoutingManager handles platform-specific routing and NAT rules.
type RoutingManager struct {
	interfaceName string
	subnetCIDR    string
}

// NewRoutingManager creates a new routing manager.
func NewRoutingManager(interfaceName, subnetCIDR string) *RoutingManager {
	return &RoutingManager{
		interfaceName: interfaceName,
		subnetCIDR:    subnetCIDR,
	}
}

// SetupNAT configures NAT/masquerading for the virtual network.
func (r *RoutingManager) SetupNAT() error {
	slog.Info("Setting up NAT for virtual network",
		"interface", r.interfaceName,
		"subnet", r.subnetCIDR,
	)

	switch runtime.GOOS {
	case "linux":
		return r.setupNATLinux()
	case "darwin":
		return r.setupNATDarwin()
	default:
		slog.Warn("NAT not supported on this platform", "os", runtime.GOOS)
		return nil
	}
}

// TeardownNAT removes NAT rules.
func (r *RoutingManager) TeardownNAT() error {
	slog.Info("Tearing down NAT for virtual network", "interface", r.interfaceName)

	switch runtime.GOOS {
	case "linux":
		return r.teardownNATLinux()
	case "darwin":
		return r.teardownNATDarwin()
	default:
		return nil
	}
}

// setupNATLinux uses iptables to set up masquerading.
func (r *RoutingManager) setupNATLinux() error {
	// Enable IP forwarding
	if err := runCmd("sysctl", "-w", "net.ipv4.ip_forward=1"); err != nil {
		slog.Warn("Failed to enable IP forwarding (may need root)", "error", err)
	}

	// Add masquerade rule for traffic from the virtual network
	if err := runCmd("iptables", "-t", "nat", "-C", "POSTROUTING",
		"-s", r.subnetCIDR, "-o", r.interfaceName,
		"-j", "MASQUERADE", "2>/dev/null"); err != nil {
		// Rule doesn't exist, add it
		if err := runCmd("iptables", "-t", "nat", "-A", "POSTROUTING",
			"-s", r.subnetCIDR,
			"-j", "MASQUERADE"); err != nil {
			return fmt.Errorf("adding iptables masquerade rule: %w", err)
		}
	}

	// Allow forwarding between virtual interface and other interfaces
	if err := runCmd("iptables", "-C", "FORWARD",
		"-i", "vrin+", "-j", "ACCEPT", "2>/dev/null"); err != nil {
		runCmd("iptables", "-A", "FORWARD",
			"-i", "vrin+", "-j", "ACCEPT")
	}
	if err := runCmd("iptables", "-C", "FORWARD",
		"-o", "vrin+", "-j", "ACCEPT", "2>/dev/null"); err != nil {
		runCmd("iptables", "-A", "FORWARD",
			"-o", "vrin+", "-j", "ACCEPT")
	}

	return nil
}

// teardownNATLinux removes iptables rules.
func (r *RoutingManager) teardownNATLinux() error {
	var errs []string

	if err := runCmd("iptables", "-t", "nat", "-D", "POSTROUTING",
		"-s", r.subnetCIDR,
		"-j", "MASQUERADE"); err != nil {
		errs = append(errs, fmt.Sprintf("masquerade: %v", err))
	}

	if err := runCmd("iptables", "-D", "FORWARD",
		"-i", "vrin+", "-j", "ACCEPT"); err != nil {
		errs = append(errs, fmt.Sprintf("forward in: %v", err))
	}

	if err := runCmd("iptables", "-D", "FORWARD",
		"-o", "vrin+", "-j", "ACCEPT"); err != nil {
		errs = append(errs, fmt.Sprintf("forward out: %v", err))
	}

	if len(errs) > 0 {
		return fmt.Errorf("iptables teardown errors: %s", strings.Join(errs, "; "))
	}
	return nil
}

// setupNATDarwin uses pfctl on macOS.
func (r *RoutingManager) setupNATDarwin() error {
	if err := runCmd("sysctl", "-w", "net.inet.ip.forwarding=1"); err != nil {
		slog.Warn("Failed to enable IP forwarding (may need root)", "error", err)
	}

	// Use pfctl for NAT on macOS
	natRule := fmt.Sprintf("nat on en0 from %s to any -> (en0)\n", r.subnetCIDR)
	if err := runCmd("sh", "-c",
		fmt.Sprintf("echo '%s' | sudo pfctl -ef -", natRule)); err != nil {
		return fmt.Errorf("setting up pf NAT: %w", err)
	}

	return nil
}

// teardownNATDarwin disables pf NAT.
func (r *RoutingManager) teardownNATDarwin() error {
	runCmd("pfctl", "-d")
	return nil
}
