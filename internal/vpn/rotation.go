package vpn

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"
)

// RotationManager handles scheduled IP rotation through VPN reconnection.
type RotationManager struct {
	client       *ProtonVPNClient
	interval     time.Duration
	randomServer bool
	countries    []string
	features     []string

	mu          sync.Mutex
	running     bool
	currentIP   string
	currentSrv  string
	rotateCount int
	cancel      context.CancelFunc

	// OnRotate is called after each successful IP rotation.
	OnRotate func(oldIP, newIP, server string)
	// OnError is called when rotation fails.
	OnError func(err error)
}

// RotationStats provides statistics about the rotation process.
type RotationStats struct {
	Running     bool   `json:"running"`
	CurrentIP   string `json:"current_ip"`
	CurrentSrv  string `json:"current_server"`
	RotateCount int    `json:"rotate_count"`
	Uptime      string `json:"uptime"`
}

// NewRotationManager creates a new rotation manager.
func NewRotationManager(client *ProtonVPNClient, interval time.Duration, randomServer bool, countries, features []string) *RotationManager {
	return &RotationManager{
		client:       client,
		interval:     interval,
		randomServer: randomServer,
		countries:    countries,
		features:     features,
	}
}

// Start begins the rotation loop.
func (r *RotationManager) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running {
		return fmt.Errorf("rotation manager is already running")
	}

	// Ensure we're connected first
	status, err := r.client.Status()
	if err != nil {
		slog.Warn("Could not check VPN status, attempting connection", "error", err)
		if err := r.client.Connect(""); err != nil {
			return fmt.Errorf("initial VPN connection failed: %w", err)
		}
	}

	if !status.Connected {
		slog.Info("VPN not connected, establishing initial connection")
		if err := r.client.Connect(""); err != nil {
			return fmt.Errorf("initial VPN connection failed: %w", err)
		}
	}

	// Enable kill switch
	if err := r.client.EnableKillSwitch(); err != nil {
		slog.Warn("Failed to enable kill switch", "error", err)
	}

	r.running = true
	ctx, r.cancel = context.WithCancel(ctx)

	go r.rotationLoop(ctx)

	slog.Info("IP rotation manager started",
		"interval", r.interval,
		"random_server", r.randomServer,
	)
	return nil
}

// Stop stops the rotation loop.
func (r *RotationManager) Stop() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return nil
	}

	if r.cancel != nil {
		r.cancel()
	}
	r.running = false

	slog.Info("IP rotation manager stopped",
		"total_rotations", r.rotateCount,
	)
	return nil
}

// ForceRotate triggers an immediate IP rotation.
func (r *RotationManager) ForceRotate() error {
	slog.Info("Forcing IP rotation")
	return r.rotate()
}

// Stats returns current rotation statistics.
func (r *RotationManager) Stats() *RotationStats {
	r.mu.Lock()
	defer r.mu.Unlock()

	return &RotationStats{
		Running:     r.running,
		CurrentIP:   r.currentIP,
		CurrentSrv:  r.currentSrv,
		RotateCount: r.rotateCount,
	}
}

func (r *RotationManager) rotationLoop(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			slog.Debug("Scheduled IP rotation triggered")
			if err := r.rotate(); err != nil {
				slog.Error("IP rotation failed", "error", err)
				if r.OnError != nil {
					r.OnError(err)
				}
			}
		}
	}
}

func (r *RotationManager) rotate() error {
	oldIP := r.currentIP
	_ = oldIP

	// Get the current IP before rotation
	status, _ := r.client.Status()
	oldIP = status.IP

	// Determine the next server
	server := r.selectServer()

	slog.Info("Rotating VPN IP",
		"current_ip", oldIP,
		"next_server", server,
	)

	// Reconnect to the new server
	if err := r.client.Reconnect(server); err != nil {
		return fmt.Errorf("reconnection failed: %w", err)
	}

	// Wait for connection to stabilize
	time.Sleep(3 * time.Second)

	// Verify the new IP
	newStatus, err := r.client.Status()
	if err != nil {
		slog.Warn("Could not verify new IP after rotation", "error", err)
	} else {
		r.mu.Lock()
		r.currentIP = newStatus.IP
		r.currentSrv = newStatus.Server
		r.rotateCount++
		r.mu.Unlock()

		slog.Info("IP rotation completed",
			"old_ip", oldIP,
			"new_ip", newStatus.IP,
			"server", newStatus.Server,
			"total_rotations", r.rotateCount,
		)

		if r.OnRotate != nil {
			r.OnRotate(oldIP, newStatus.IP, newStatus.Server)
		}
	}

	return nil
}

// selectServer chooses the next VPN server based on configuration.
func (r *RotationManager) selectServer() string {
	if !r.randomServer {
		return "" // Use default/fastest
	}

	// If countries are specified, try to pick a server in one of them
	if len(r.countries) > 0 {
		country := r.countries[rand.Intn(len(r.countries))]
		return country
	}

	return "" // Empty = let ProtonVPN pick the fastest
}
