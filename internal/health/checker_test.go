package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewChecker(t *testing.T) {
	checker := NewChecker("https://ifconfig.me", 5*time.Second, 60*time.Second)
	if checker == nil {
		t.Fatal("NewChecker() returned nil")
	}
	if checker.verifyURL != "https://ifconfig.me" {
		t.Errorf("Expected verify URL https://ifconfig.me, got %s", checker.verifyURL)
	}
	if checker.timeout != 5*time.Second {
		t.Errorf("Expected timeout 5s, got %v", checker.timeout)
	}
}

func TestGetPublicIP(t *testing.T) {
	// Create a test server that returns an IP
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("203.0.113.42"))
	}))
	defer ts.Close()

	checker := NewChecker(ts.URL, 5*time.Second, 60*time.Second)
	ip, err := checker.GetPublicIP(context.Background())
	if err != nil {
		t.Fatalf("GetPublicIP() error: %v", err)
	}
	if ip != "203.0.113.42" {
		t.Errorf("Expected IP 203.0.113.42, got %s", ip)
	}
}

func TestGetPublicIPWithIPv6(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("2001:db8::1"))
	}))
	defer ts.Close()

	checker := NewChecker(ts.URL, 5*time.Second, 60*time.Second)
	ip, err := checker.GetPublicIP(context.Background())
	if err != nil {
		t.Fatalf("GetPublicIP() error: %v", err)
	}
	if ip != "2001:db8::1" {
		t.Errorf("Expected IP 2001:db8::1, got %s", ip)
	}
}

func TestGetPublicIPTimeout(t *testing.T) {
	// Create a server that never responds
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.Write([]byte("203.0.113.42"))
	}))
	defer ts.Close()

	checker := NewChecker(ts.URL, 100*time.Millisecond, 60*time.Second)
	_, err := checker.GetPublicIP(context.Background())
	if err == nil {
		t.Fatal("Expected timeout error")
	}
}

func TestCheckSuccess(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("1.2.3.4"))
	}))
	defer ts.Close()

	checker := NewChecker(ts.URL, 5*time.Second, 60*time.Second)
	result := checker.Check(context.Background())

	if !result.Success {
		t.Errorf("Expected success, got error: %s", result.ErrorMessage)
	}
	if result.PublicIP != "1.2.3.4" {
		t.Errorf("Expected IP 1.2.3.4, got %s", result.PublicIP)
	}
	if result.CheckedAt.IsZero() {
		t.Error("Expected CheckedAt to be set")
	}
}

func TestCheckFailure(t *testing.T) {
	checker := NewChecker("http://127.0.0.1:1", 100*time.Millisecond, 60*time.Second)
	result := checker.Check(context.Background())

	if result.Success {
		t.Error("Expected failure")
	}
	if result.ErrorMessage == "" {
		t.Error("Expected error message")
	}
}
