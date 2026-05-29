// Package notify provides desktop notifications for IP rotation events.
package notify

import (
	"fmt"
	"log/slog"
	"os/exec"
	"runtime"
	"strings"
)

// Notifier sends desktop notifications.
type Notifier struct {
	enabled bool
}

// New creates a new Notifier. If the platform doesn't support desktop
// notifications, notifications are silently ignored.
func New(enabled bool) *Notifier {
	return &Notifier{enabled: enabled}
}

// Notify sends a desktop notification.
func (n *Notifier) Notify(title, message string) {
	if !n.enabled {
		return
	}

	switch runtime.GOOS {
	case "linux":
		n.notifyLinux(title, message)
	case "darwin":
		n.notifyDarwin(title, message)
	default:
		slog.Debug("Desktop notifications not supported on this platform", "os", runtime.GOOS)
	}
}

// NotifyIPChange sends a notification for an IP rotation event.
func (n *Notifier) NotifyIPChange(oldIP, newIP, server string) {
	if !n.enabled {
		return
	}
	n.Notify(
		"🔄 IP Rotated",
		fmt.Sprintf("%s → %s\nServer: %s", oldIP, newIP, server),
	)
}

// NotifyError sends a notification for an error.
func (n *Notifier) NotifyError(err error) {
	if !n.enabled {
		return
	}
	n.Notify("⚠️ VRIN Error", err.Error())
}

func (n *Notifier) notifyLinux(title, message string) {
	if _, err := exec.LookPath("notify-send"); err != nil {
		slog.Debug("notify-send not available", "error", err)
		return
	}
	if err := exec.Command("notify-send", title, message).Run(); err != nil {
		slog.Warn("Failed to send desktop notification", "error", err)
	}
}

func (n *Notifier) notifyDarwin(title, message string) {
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, escapeAppleScript(message), escapeAppleScript(title))
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		slog.Warn("Failed to send macOS notification", "error", err)
	}
}

func escapeAppleScript(s string) string {
	return strings.NewReplacer(`"`, `\"`, `\`, `\\`).Replace(s)
}
