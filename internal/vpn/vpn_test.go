package vpn

import (
	"testing"
)

func TestNewProtonVPN(t *testing.T) {
	client := NewProtonVPN(true)
	if client == nil {
		t.Fatal("NewProtonVPN() returned nil")
	}
	if !client.killSwitch {
		t.Error("Expected kill switch enabled")
	}
}

func TestNewProtonVPNNoKillSwitch(t *testing.T) {
	client := NewProtonVPN(false)
	if client == nil {
		t.Fatal("NewProtonVPN() returned nil")
	}
	if client.killSwitch {
		t.Error("Expected kill switch disabled")
	}
}

func TestParseStatusTextConnected(t *testing.T) {
	client := NewProtonVPN(false)
	data := []byte(`ProtonVPN Status:
    Connected: Yes
    Server: CH-US-22#47
    Country: Switzerland
    IP Address: 185.159.157.12
`)

	status := client.parseStatusText(data)
	if !status.Connected {
		t.Error("Expected connected status")
	}
	if status.Server != "CH-US-22#47" {
		t.Errorf("Expected server CH-US-22#47, got %s", status.Server)
	}
	if status.Country != "Switzerland" {
		t.Errorf("Expected country Switzerland, got %s", status.Country)
	}
	if status.IP != "185.159.157.12" {
		t.Errorf("Expected IP 185.159.157.12, got %s", status.IP)
	}
}

func TestParseStatusTextDisconnected(t *testing.T) {
	client := NewProtonVPN(false)
	data := []byte(`ProtonVPN Status:
    Connected: No
`)

	status := client.parseStatusText(data)
	if status.Connected {
		t.Error("Expected disconnected status")
	}
}

func TestParseStatusTextWithColonInValue(t *testing.T) {
	client := NewProtonVPN(false)
	data := []byte(`ProtonVPN Status:
    Server: US-CA#05
    IP: 10.0.0.1
    Connected: Yes
`)

	status := client.parseStatusText(data)
	if !status.Connected {
		t.Error("Expected connected status")
	}
	if status.Server != "US-CA#05" {
		t.Errorf("Expected server US-CA#05, got %s", status.Server)
	}
	if status.IP != "10.0.0.1" {
		t.Errorf("Expected IP 10.0.0.1, got %s", status.IP)
	}
}

func TestRotationManagerInit(t *testing.T) {
	client := NewProtonVPN(true)
	rotator := NewRotationManager(client, 300, true, false, []string{}, []string{})

	if rotator == nil {
		t.Fatal("NewRotationManager() returned nil")
	}
	if rotator.interval != 300 {
		t.Errorf("Expected interval 300, got %v", rotator.interval)
	}
	if !rotator.randomServer {
		t.Error("Expected randomServer true")
	}
}
