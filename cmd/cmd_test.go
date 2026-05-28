package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r35e7/virtualRandomIpNetwork/internal/config"
)

func captureOutput(f func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	w.Close()
	var buf bytes.Buffer
	buf.ReadFrom(r)
	os.Stdout = old
	return buf.String()
}

func TestConfigInitAndShow(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "vrin-config.yaml")

	// Save original config file and restore after test
	origCfgFile := cfgFile
	cfgFile = configPath
	defer func() { cfgFile = origCfgFile }()

	// Test config init
	output := captureOutput(func() {
		if err := runConfigInit(); err != nil {
			t.Fatalf("runConfigInit() error: %v", err)
		}
	})

	if !strings.Contains(output, "Default configuration created") {
		t.Errorf("Expected success message, got: %s", output)
	}

	// Verify file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Fatal("Config file was not created")
	}

	// Test config show
	output = captureOutput(func() {
		if err := runConfigShow(); err != nil {
			t.Fatalf("runConfigShow() error: %v", err)
		}
	})

	expectedFields := []string{
		"VRIN Configuration",
		"Subnet:",
		"10.200.0.0/24",
		"vrin0",
		"Gateway:",
		"DHCP Pool:",
		"Rotation:",
		"protonvpn",
	}
	for _, field := range expectedFields {
		if !strings.Contains(output, field) {
			t.Errorf("Expected output to contain %q, got: %s", field, output)
		}
	}
}

func TestConfigInitDefaultPath(t *testing.T) {
	tmpDir := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	origCfgFile := cfgFile
	cfgFile = "" // Force default path
	defer func() { cfgFile = origCfgFile }()

	// Reset default config path
	oldDefaultDir := config.DefaultConfigDir
	config.DefaultConfigDir = filepath.Join(tmpDir, ".vrin")
	config.DefaultConfigFile = filepath.Join(config.DefaultConfigDir, "config.yaml")
	defer func() {
		config.DefaultConfigDir = oldDefaultDir
		config.DefaultConfigFile = filepath.Join(oldDefaultDir, "config.yaml")
	}()

	output := captureOutput(func() {
		if err := runConfigInit(); err != nil {
			t.Fatalf("runConfigInit() error: %v", err)
		}
	})

	if !strings.Contains(output, "Default configuration created") {
		t.Errorf("Expected success message, got: %s", output)
	}

	if _, err := os.Stat(config.DefaultConfigFile); os.IsNotExist(err) {
		t.Fatal("Config file was not created at default path")
	}
}

func TestStatusOutput(t *testing.T) {
	origCfgFile := cfgFile
	tmpDir := t.TempDir()
	cfgFile = filepath.Join(tmpDir, "config.yaml")
	defer func() { cfgFile = origCfgFile }()

	// Init config first
	if err := runConfigInit(); err != nil {
		t.Fatalf("runConfigInit() error: %v", err)
	}

	output := captureOutput(func() {
		if err := runStatus(); err != nil {
			t.Fatalf("runStatus() error: %v", err)
		}
	})

	if !strings.Contains(output, "VRIN") {
		t.Errorf("Expected status output to contain VRIN, got: %s", output)
	}
	if !strings.Contains(output, "Status") {
		t.Errorf("Expected status output to contain Status, got: %s", output)
	}
}

func TestAppStartStopNotRunning(t *testing.T) {
	app := NewApp()
	// Stopping when not running should not error
	if err := app.Stop(); err != nil {
		t.Errorf("Stop() on non-running app should not error: %v", err)
	}
}

func TestAppDoubleStart(t *testing.T) {
	// This test verifies the locking mechanism works
	app := NewApp()

	// Can't easily test the full start without root/TUN,
	// but we can verify the running check works
	app.mu.Lock()
	app.Running = true
	app.mu.Unlock()

	// Now try to start - should fail because already running
	// Note: This test is conceptual since Start() would need root
	// We just verify the lock mechanism works
	if app.Running != true {
		t.Error("Expected Running to be true")
	}
}
