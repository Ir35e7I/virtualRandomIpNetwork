package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg == nil {
		t.Fatal("DefaultConfig() returned nil")
	}
	if cfg.Network.Subnet != "10.200.0.0/24" {
		t.Errorf("expected subnet 10.200.0.0/24, got %s", cfg.Network.Subnet)
	}
	if cfg.Network.InterfaceName != "vrin0" {
		t.Errorf("expected interface vrin0, got %s", cfg.Network.InterfaceName)
	}
	if cfg.Network.GatewayIP != "10.200.0.1" {
		t.Errorf("expected gateway 10.200.0.1, got %s", cfg.Network.GatewayIP)
	}
	if cfg.VPN.Provider != "protonvpn" {
		t.Errorf("expected provider protonvpn, got %s", cfg.VPN.Provider)
	}
	if cfg.VPN.Rotation.Interval != 5*time.Minute {
		t.Errorf("expected rotation interval 5m, got %v", cfg.VPN.Rotation.Interval)
	}
	if cfg.Health.VerifyURL != "https://ifconfig.me" {
		t.Errorf("expected verify URL https://ifconfig.me, got %s", cfg.Health.VerifyURL)
	}
}

func TestSaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	cfg := DefaultConfig()
	cfg.Network.InterfaceName = "testvrin0"
	cfg.VPN.Rotation.Interval = 10 * time.Minute

	if err := cfg.Save(cfgPath); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		t.Fatal("config file was not created")
	}

	loaded, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if loaded.Network.InterfaceName != "testvrin0" {
		t.Errorf("expected interface testvrin0, got %s", loaded.Network.InterfaceName)
	}
	if loaded.VPN.Rotation.Interval != 10*time.Minute {
		t.Errorf("expected rotation interval 10m, got %v", loaded.VPN.Rotation.Interval)
	}
}

func TestLoadCreatesDefaultOnMissing(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "nonexistent", "config.yaml")

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() should create defaults on missing file, got error: %v", err)
	}
	if cfg == nil {
		t.Fatal("Load() returned nil config")
	}
}

func TestParseSubnet(t *testing.T) {
	cfg := DefaultConfig()
	ipnet, err := cfg.Network.ParseSubnet()
	if err != nil {
		t.Fatalf("ParseSubnet() error: %v", err)
	}
	if ipnet == nil {
		t.Fatal("ParseSubnet() returned nil")
	}
}

func TestGatewayIPAddr(t *testing.T) {
	cfg := DefaultConfig()
	ip := cfg.Network.GatewayIPAddr()
	if ip == nil {
		t.Fatal("GatewayIPAddr() returned nil")
	}
	if ip.String() != "10.200.0.1" {
		t.Errorf("expected 10.200.0.1, got %s", ip.String())
	}
}

func TestDHCPRange(t *testing.T) {
	r := DHCPRange{Start: "10.200.0.10", End: "10.200.0.100"}
	if r.DHCPStart() == nil || r.DHCPStart().String() != "10.200.0.10" {
		t.Errorf("unexpected DHCP start: %v", r.DHCPStart())
	}
	if r.DHCPEnd() == nil || r.DHCPEnd().String() != "10.200.0.100" {
		t.Errorf("unexpected DHCP end: %v", r.DHCPEnd())
	}
}
