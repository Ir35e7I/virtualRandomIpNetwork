// Package config provides configuration management for the virtual network.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Default paths
var (
	DefaultConfigDir  = filepath.Join(os.Getenv("HOME"), ".vrin")
	DefaultConfigFile = filepath.Join(DefaultConfigDir, "config.yaml")
)

// Config represents the complete application configuration.
type Config struct {
	Network NetworkConfig `yaml:"network"`
	VPN     VPNConfig     `yaml:"vpn"`
	Health  HealthConfig  `yaml:"health"`
}

// NetworkConfig defines the virtual network settings.
type NetworkConfig struct {
	// Subnet is the CIDR for the virtual network (e.g., "10.200.0.0/24").
	Subnet string `yaml:"subnet"`
	// InterfaceName is the name of the TUN interface (e.g., "vrin0").
	InterfaceName string `yaml:"interface_name"`
	// GatewayIP is the IP of the gateway on the virtual network.
	GatewayIP string `yaml:"gateway_ip"`
	// DHCPRange defines the pool of IPs available for DHCP leases.
	DHCPRange DHCPRange `yaml:"dhcp_range"`
	// LeaseDuration is how long a DHCP lease is valid.
	LeaseDuration time.Duration `yaml:"lease_duration"`
	// DNSServers are DNS resolvers pushed to DHCP clients.
	DNSServers []string `yaml:"dns_servers"`
}

// DHCPRange defines the start and end of the DHCP pool.
type DHCPRange struct {
	Start string `yaml:"start"`
	End   string `yaml:"end"`
}

// VPNConfig defines the VPN provider settings.
type VPNConfig struct {
	// Provider is the VPN provider name (currently "protonvpn").
	Provider string `yaml:"provider"`
	// Rotation configures automatic IP rotation.
	Rotation RotationConfig `yaml:"rotation"`
	// KillSwitch enables ProtonVPN's kill switch during rotation.
	KillSwitch bool `yaml:"kill_switch"`
}

// RotationConfig defines IP rotation behavior.
type RotationConfig struct {
	// Enabled enables automatic IP rotation.
	Enabled bool `yaml:"enabled"`
	// Interval is the time between rotations.
	Interval time.Duration `yaml:"interval"`
	// RandomServer picks a random server instead of the fastest.
	RandomServer bool `yaml:"random_server"`
	// Countries restricts rotation to specific country codes (empty = all).
	Countries []string `yaml:"countries"`
	// Features is a list of server features to filter by (e.g., "p2p", "tor").
	Features []string `yaml:"features,omitempty"`
}

// HealthConfig defines health check settings.
type HealthConfig struct {
	// CheckInterval is how often to verify connectivity.
	CheckInterval time.Duration `yaml:"check_interval"`
	// VerifyURL is the endpoint used to check the public IP.
	VerifyURL string `yaml:"verify_url"`
	// Timeout is the timeout for health check requests.
	Timeout time.Duration `yaml:"timeout"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Network: NetworkConfig{
			Subnet:         "10.200.0.0/24",
			InterfaceName:  "vrin0",
			GatewayIP:      "10.200.0.1",
			LeaseDuration:  24 * time.Hour,
			DHCPRange: DHCPRange{
				Start: "10.200.0.10",
				End:   "10.200.0.100",
			},
			DNSServers: []string{"1.1.1.1", "9.9.9.9"},
		},
		VPN: VPNConfig{
			Provider:   "protonvpn",
			KillSwitch: true,
			Rotation: RotationConfig{
				Enabled:      true,
				Interval:     5 * time.Minute,
				RandomServer: true,
				Countries:    []string{},
				Features:     []string{},
			},
		},
		Health: HealthConfig{
			CheckInterval: 60 * time.Second,
			VerifyURL:     "https://ifconfig.me",
			Timeout:       10 * time.Second,
		},
	}
}

// Load reads the configuration from file, creating defaults if missing.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigFile
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := DefaultConfig()
			if err := cfg.Save(path); err != nil {
				return nil, fmt.Errorf("creating default config: %w", err)
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	return cfg, nil
}

// Save writes the configuration to the given path.
func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}

	return nil
}

// ParseSubnet parses the configured subnet CIDR.
func (n *NetworkConfig) ParseSubnet() (*net.IPNet, error) {
	_, ipnet, err := net.ParseCIDR(n.Subnet)
	if err != nil {
		return nil, fmt.Errorf("invalid subnet %q: %w", n.Subnet, err)
	}
	return ipnet, nil
}

// GatewayIPAddr parses the gateway IP address.
func (n *NetworkConfig) GatewayIPAddr() net.IP {
	return net.ParseIP(n.GatewayIP)
}

// DHCPStart parses the DHCP range start IP.
func (d *DHCPRange) DHCPStart() net.IP {
	return net.ParseIP(d.Start)
}

// DHCPEnd parses the DHCP range end IP.
func (d *DHCPRange) DHCPEnd() net.IP {
	return net.ParseIP(d.End)
}
