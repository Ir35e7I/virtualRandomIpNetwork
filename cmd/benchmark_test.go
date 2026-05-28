package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/r35e7/virtualRandomIpNetwork/internal/config"
)

// ============================================================
// Config benchmarks
// ============================================================

func BenchmarkConfigSave(b *testing.B) {
	tmpDir := b.TempDir()
	cfg := config.DefaultConfig()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		path := filepath.Join(tmpDir, "config.yaml")
		if err := cfg.Save(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConfigLoad(b *testing.B) {
	tmpDir := b.TempDir()
	cfg := config.DefaultConfig()
	path := filepath.Join(tmpDir, "config.yaml")
	if err := cfg.Save(path); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := config.Load(path)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// ============================================================
// Output capture benchmark
// ============================================================

func BenchmarkCaptureOutput(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		captureOutput(func() {
			os.Stdout.WriteString("test output\n")
		})
	}
}

// ============================================================
// Mock operations benchmarks
// ============================================================

func BenchmarkAppStop(b *testing.B) {
	mockFact := newMockFactory()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		app := &App{
			netFactory: mockFact,
			vpnFactory: mockFact,
		}
		app.TUN = mockFact.TUN
		app.DHCP = mockFact.DHCP
		app.Router = mockFact.Router
		app.Client = mockFact.VPN
		app.Rotator = mockFact.Rotator
		app.Running = true

		if err := app.Stop(); err != nil {
			b.Fatal(err)
		}
	}
}

// ============================================================
// Parallel benchmarks
// ============================================================

func BenchmarkConfigSaveParallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		tmpDir := b.TempDir()
		cfg := config.DefaultConfig()

		for pb.Next() {
			path := filepath.Join(tmpDir, "config.yaml")
			if err := cfg.Save(path); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkAppStopParallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			app := &App{
				netFactory: &mockFactory{
					TUN:     &mockTUN{name: "vrin0"},
					DHCP:    &mockDHCP{},
					Router:  &mockRouter{},
					VPN:     &mockVPN{},
					Rotator: &mockRotator{},
				},
				vpnFactory: &mockFactory{
					TUN:     &mockTUN{name: "vrin0"},
					DHCP:    &mockDHCP{},
					Router:  &mockRouter{},
					VPN:     &mockVPN{},
					Rotator: &mockRotator{},
				},
			}
			app.TUN = &mockTUN{name: "vrin0"}
			app.DHCP = &mockDHCP{}
			app.Router = &mockRouter{}
			app.Client = &mockVPN{}
			app.Rotator = &mockRotator{}
			app.Running = true

			_ = app.Stop()
		}
	})
}

// ============================================================
// Config show benchmarks
// ============================================================

func BenchmarkConfigShowOutput(b *testing.B) {
	tmpDir := b.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	origCfgFile := cfgFile
	cfgFile = configPath
	defer func() { cfgFile = origCfgFile }()

	cfg := config.DefaultConfig()
	if err := cfg.Save(configPath); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		captureOutput(func() {
			_ = runConfigShow()
		})
	}
}
