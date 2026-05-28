// Package network manages the virtual TUN interface, DHCP server, and routing.
package network

import (
	"fmt"
	"net"
	"os/exec"
	"runtime"

	"github.com/songgao/water"
)

// TUNInterface wraps a TUN device and provides platform-specific configuration.
type TUNInterface struct {
	Interface *water.Interface
	Name      string
	Subnet    *net.IPNet
	GatewayIP net.IP
}

// NewTUNInterface creates and configures a new TUN interface.
func NewTUNInterface(name string, subnet *net.IPNet, gatewayIP net.IP) (*TUNInterface, error) {
	config := water.Config{
		DeviceType: water.TUN,
	}
	config.Name = name

	iface, err := water.New(config)
	if err != nil {
		return nil, fmt.Errorf("creating TUN interface: %w", err)
	}

	tun := &TUNInterface{
		Interface: iface,
		Name:      iface.Name(), // Use actual name from OS
		Subnet:    subnet,
		GatewayIP: gatewayIP,
	}

	if err := tun.configure(); err != nil {
		tun.Close()
		return nil, fmt.Errorf("configuring TUN interface: %w", err)
	}

	return tun, nil
}

// configure sets up the interface IP address and brings it up.
func (t *TUNInterface) configure() error {
	switch runtime.GOOS {
	case "linux":
		return t.configureLinux()
	case "darwin":
		return t.configureDarwin()
	case "windows":
		return t.configureWindows()
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}

func (t *TUNInterface) configureLinux() error {
	// Assign IP address to the TUN interface
	if err := runCmd("ip", "addr", "add", fmt.Sprintf("%s/%d", t.GatewayIP.String(), maskBits(t.Subnet)), "dev", t.Name); err != nil {
		return fmt.Errorf("setting IP address: %w", err)
	}
	// Bring the interface up
	if err := runCmd("ip", "link", "set", "dev", t.Name, "up"); err != nil {
		return fmt.Errorf("bringing interface up: %w", err)
	}
	return nil
}

func (t *TUNInterface) configureDarwin() error {
	// Assign IP and bring up on macOS
	if err := runCmd("ifconfig", t.Name, t.GatewayIP.String(), t.GatewayIP.String(), "up"); err != nil {
		return fmt.Errorf("configuring interface on macOS: %w", err)
	}
	// Add route for the subnet
	if err := runCmd("route", "-n", "add", "-net", t.Subnet.String(), t.GatewayIP.String()); err != nil {
		return fmt.Errorf("adding route on macOS: %w", err)
	}
	return nil
}

func (t *TUNInterface) configureWindows() error {
	// Use netsh on Windows
	if err := runCmd("netsh", "interface", "ip", "set", "address",
		fmt.Sprintf("name=%s", t.Name),
		fmt.Sprintf("source=static addr=%s mask=%s", t.GatewayIP.String(), net.IP(t.Subnet.Mask).String()),
	); err != nil {
		return fmt.Errorf("configuring interface on Windows: %w", err)
	}
	return nil
}

// Close removes the TUN interface.
func (t *TUNInterface) Close() error {
	if t.Interface != nil {
		return t.Interface.Close()
	}
	return nil
}

// CleanUp removes the TUN interface using platform-specific tools.
func (t *TUNInterface) CleanUp() error {
	switch runtime.GOOS {
	case "linux":
		return runCmd("ip", "link", "delete", t.Name)
	case "darwin":
		return nil // TUN interfaces are auto-cleaned on close
	case "windows":
		return nil // TUN interfaces are auto-cleaned on close
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}

// Read reads a packet from the TUN interface.
func (t *TUNInterface) Read(buf []byte) (int, error) {
	return t.Interface.Read(buf)
}

// Write writes a packet to the TUN interface.
func (t *TUNInterface) Write(buf []byte) (int, error) {
	return t.Interface.Write(buf)
}

// maskBits returns the number of bits in a subnet mask.
func maskBits(ipnet *net.IPNet) int {
	ones, _ := ipnet.Mask.Size()
	return ones
}

// runCmd executes a system command.
func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %v failed: %w\nOutput: %s", name, args, err, string(output))
	}
	return nil
}
