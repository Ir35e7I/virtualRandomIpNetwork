// Package config provides configuration management for the virtual network.
package config

import (
	"errors"
	"fmt"
	"math/rand"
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
	Notify  NotifyConfig  `yaml:"notify"`
	Webhook WebhookConfig `yaml:"webhook"`
}

// NetworkConfig defines the virtual network settings.
type NetworkConfig struct {
	Subnet        string        `yaml:"subnet"`
	InterfaceName string        `yaml:"interface_name"`
	GatewayIP     string        `yaml:"gateway_ip"`
	DHCPRange     DHCPRange     `yaml:"dhcp_range"`
	LeaseDuration time.Duration `yaml:"lease_duration"`
	DNSServers    []string      `yaml:"dns_servers"`
}

// DHCPRange defines the start and end of the DHCP pool.
type DHCPRange struct {
	Start string `yaml:"start"`
	End   string `yaml:"end"`
}

// VPNConfig defines the VPN provider settings.
type VPNConfig struct {
	Provider   string         `yaml:"provider"`
	Rotation   RotationConfig `yaml:"rotation"`
	KillSwitch bool           `yaml:"kill_switch"`
}

// RotationConfig defines IP rotation behavior.
type RotationConfig struct {
	Enabled      bool          `yaml:"enabled"`
	Interval     time.Duration `yaml:"interval"`
	RandomServer bool          `yaml:"random_server"`
	Stealth      bool          `yaml:"stealth"`
	Countries    []string      `yaml:"countries"`
	Features     []string      `yaml:"features,omitempty"`
}

// HealthConfig defines health check settings.
type HealthConfig struct {
	CheckInterval time.Duration `yaml:"check_interval"`
	VerifyURL     string        `yaml:"verify_url"`
	Timeout       time.Duration `yaml:"timeout"`
}

// NotifyConfig defines desktop notification settings.
type NotifyConfig struct {
	Enabled     bool `yaml:"enabled"`
	OnRotation  bool `yaml:"on_rotation"`
	OnError     bool `yaml:"on_error"`
	OnStartStop bool `yaml:"on_start_stop"`
}

// WebhookConfig defines webhook settings for IP rotation callbacks.
type WebhookConfig struct {
	URL     string `yaml:"url"`
	Enabled bool   `yaml:"enabled"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Network: NetworkConfig{
			Subnet:        "10.200.0.0/24",
			InterfaceName: "vrin0",
			GatewayIP:     "10.200.0.1",
			LeaseDuration: 24 * time.Hour,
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
				Stealth:      false,
				Countries:    []string{},
				Features:     []string{},
			},
		},
		Health: HealthConfig{
			CheckInterval: 60 * time.Second,
			VerifyURL:     "https://ifconfig.me",
			Timeout:       10 * time.Second,
		},
		Notify: NotifyConfig{
			Enabled:     true,
			OnRotation:  true,
			OnError:     true,
			OnStartStop: false,
		},
		Webhook: WebhookConfig{
			URL:     "",
			Enabled: false,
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

// GetEffectiveInterval returns the rotation interval, randomized for stealth mode.
func (r *RotationConfig) GetEffectiveInterval() time.Duration {
	if !r.Stealth {
		return r.Interval
	}
	// Randomize interval by ±50%
	jitter := time.Duration(float64(r.Interval) * (0.5 + rand.Float64()))
	return jitter
}

// Validate checks the configuration for errors.
func (c *Config) Validate() error {
	var errs []error

	// Validate Subnet
	if _, _, err := net.ParseCIDR(c.Network.Subnet); err != nil {
		errs = append(errs, fmt.Errorf("network.subnet: invalid CIDR %q: %w", c.Network.Subnet, err))
	}

	// Validate Gateway IP
	if c.Network.GatewayIP == "" {
		errs = append(errs, errors.New("network.gateway_ip: must not be empty"))
	} else if net.ParseIP(c.Network.GatewayIP) == nil {
		errs = append(errs, fmt.Errorf("network.gateway_ip: invalid IP %q", c.Network.GatewayIP))
	}

	// Validate DHCP Range
	if c.Network.DHCPRange.Start == "" {
		errs = append(errs, errors.New("network.dhcp_range.start: must not be empty"))
	} else if net.ParseIP(c.Network.DHCPRange.Start) == nil {
		errs = append(errs, fmt.Errorf("network.dhcp_range.start: invalid IP %q", c.Network.DHCPRange.Start))
	}
	if c.Network.DHCPRange.End == "" {
		errs = append(errs, errors.New("network.dhcp_range.end: must not be empty"))
	} else if net.ParseIP(c.Network.DHCPRange.End) == nil {
		errs = append(errs, fmt.Errorf("network.dhcp_range.end: invalid IP %q", c.Network.DHCPRange.End))
	}

	// Validate DNS servers
	for i, dns := range c.Network.DNSServers {
		if net.ParseIP(dns) == nil {
			errs = append(errs, fmt.Errorf("network.dns_servers[%d]: invalid IP %q", i, dns))
		}
	}

	// Validate lease duration
	if c.Network.LeaseDuration <= 0 {
		errs = append(errs, errors.New("network.lease_duration: must be positive"))
	}

	// Validate VPN
	if c.VPN.Provider == "" {
		errs = append(errs, errors.New("vpn.provider: must not be empty"))
	}

	// Validate rotation interval
	if c.VPN.Rotation.Interval <= 0 {
		errs = append(errs, errors.New("vpn.rotation.interval: must be positive"))
	}

	// Validate health
	if c.Health.VerifyURL == "" {
		errs = append(errs, errors.New("health.verify_url: must not be empty"))
	}
	if c.Health.CheckInterval <= 0 {
		errs = append(errs, errors.New("health.check_interval: must be positive"))
	}
	if c.Health.Timeout <= 0 {
		errs = append(errs, errors.New("health.timeout: must be positive"))
	}

	// Validate webhook URL (if enabled)
	if c.Webhook.Enabled && c.Webhook.URL == "" {
		errs = append(errs, errors.New("webhook: enabled but url is empty"))
	}

	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("config validation failed (%d errors): %w", len(errs), errors.Join(errs...))
}

// Profile is a named configuration preset.
type Profile struct {
	Name   string  `yaml:"name"`
	Config *Config `yaml:"config"`
}

// ProfileStore manages named configuration profiles.
type ProfileStore struct {
	Profiles []Profile `yaml:"profiles"`
	Active   string    `yaml:"active"`
}

const profilesFile = "profiles.yaml"

// SaveProfile saves the current configuration as a named profile.
func SaveProfile(name string, cfg *Config) error {
	profiles := loadProfiles()
	updated := false
	for i, p := range profiles.Profiles {
		if p.Name == name {
			profiles.Profiles[i].Config = cfg
			updated = true
			break
		}
	}
	if !updated {
		profiles.Profiles = append(profiles.Profiles, Profile{Name: name, Config: cfg})
	}
	profiles.Active = name
	return saveProfiles(profiles)
}

// LoadProfile loads a named profile configuration.
func LoadProfile(name string) (*Config, error) {
	profiles := loadProfiles()
	for _, p := range profiles.Profiles {
		if p.Name == name {
			return p.Config, nil
		}
	}
	return nil, fmt.Errorf("profile %q not found", name)
}

// ListProfiles returns all saved profiles.
func ListProfiles() []Profile {
	return loadProfiles().Profiles
}

// DeleteProfile removes a named profile.
func DeleteProfile(name string) error {
	profiles := loadProfiles()
	found := false
	for i, p := range profiles.Profiles {
		if p.Name == name {
			profiles.Profiles = append(profiles.Profiles[:i], profiles.Profiles[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("profile %q not found", name)
	}
	if profiles.Active == name {
		profiles.Active = ""
	}
	return saveProfiles(profiles)
}

func loadProfiles() *ProfileStore {
	path := filepath.Join(DefaultConfigDir, profilesFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return &ProfileStore{Profiles: []Profile{}}
	}
	var ps ProfileStore
	if err := yaml.Unmarshal(data, &ps); err != nil {
		return &ProfileStore{Profiles: []Profile{}}
	}
	return &ps
}

func saveProfiles(ps *ProfileStore) error {
	dir := DefaultConfigDir
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating profiles directory: %w", err)
	}
	path := filepath.Join(dir, profilesFile)
	data, err := yaml.Marshal(ps)
	if err != nil {
		return fmt.Errorf("marshaling profiles: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
