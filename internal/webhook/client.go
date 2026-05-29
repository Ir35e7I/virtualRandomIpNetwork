// Package webhook sends HTTP callbacks when IP rotation occurs.
package webhook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Payload is the JSON payload sent to the webhook URL.
type Payload struct {
	Event     string `json:"event"`
	OldIP     string `json:"old_ip"`
	NewIP     string `json:"new_ip"`
	Server    string `json:"server"`
	Timestamp string `json:"timestamp"`
	Version   string `json:"version"`
}

// Client sends webhook notifications.
type Client struct {
	url     string
	client  *http.Client
	version string
}

// New creates a new webhook client. If url is empty, the client is a no-op.
func New(url, version string) *Client {
	return &Client{
		url:     url,
		version: version,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Send sends a webhook notification about an IP rotation.
func (w *Client) Send(oldIP, newIP, server string) error {
	if w.url == "" {
		return nil
	}

	payload := Payload{
		Event:     "ip_rotation",
		OldIP:     oldIP,
		NewIP:     newIP,
		Server:    server,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Version:   w.version,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling webhook payload: %w", err)
	}

	resp, err := w.client.Post(w.url, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("sending webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned non-2xx status: %d", resp.StatusCode)
	}

	slog.Debug("Webhook sent successfully", "url", w.url, "status", resp.StatusCode)
	return nil
}
