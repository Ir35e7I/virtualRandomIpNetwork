// Package health provides connectivity and IP address verification.
package health

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Checker monitors VPN connectivity and IP address changes.
type Checker struct {
	verifyURL     string
	timeout       time.Duration
	checkInterval time.Duration
	client        *http.Client
}

// CheckResult contains the result of a health check.
type CheckResult struct {
	Success      bool      `json:"success"`
	PublicIP     string    `json:"public_ip,omitempty"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CheckedAt    time.Time `json:"checked_at"`
}

// NewChecker creates a new health checker.
func NewChecker(verifyURL string, timeout, checkInterval time.Duration) *Checker {
	return &Checker{
		verifyURL:     verifyURL,
		timeout:       timeout,
		checkInterval: checkInterval,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// GetPublicIP retrieves the current public IP address.
func (c *Checker) GetPublicIP(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.verifyURL, nil)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}

	ip := strings.TrimSpace(string(body))

	// Validate it looks like an IP address
	if !strings.Contains(ip, ".") && !strings.Contains(ip, ":") {
		return "", fmt.Errorf("response is not a valid IP: %s", ip)
	}

	return ip, nil
}

// Check performs a health check and returns the result.
func (c *Checker) Check(ctx context.Context) *CheckResult {
	result := &CheckResult{
		CheckedAt: time.Now(),
	}

	ip, err := c.GetPublicIP(ctx)
	if err != nil {
		result.ErrorMessage = err.Error()
		return result
	}

	result.Success = true
	result.PublicIP = ip
	return result
}

// Watch starts watching the public IP and calling the callback on changes.
func (c *Checker) Watch(ctx context.Context, onIPChange func(oldIP, newIP string)) {
	ticker := time.NewTicker(c.checkInterval)
	defer ticker.Stop()

	var lastIP string

	// Initial check
	if result := c.Check(ctx); result.Success {
		lastIP = result.PublicIP
		slog.Info("Initial IP detected", "ip", lastIP)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			result := c.Check(ctx)
			if !result.Success {
				slog.Warn("Health check failed", "error", result.ErrorMessage)
				continue
			}

			if result.PublicIP != lastIP && lastIP != "" {
				slog.Info("IP address changed",
					"old_ip", lastIP,
					"new_ip", result.PublicIP,
				)
				if onIPChange != nil {
					onIPChange(lastIP, result.PublicIP)
				}
			}
			lastIP = result.PublicIP
		}
	}
}
