package network

import (
	"net"
	"testing"
)

func TestCompareIPs(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"10.0.0.1", "10.0.0.2", -1},
		{"10.0.0.5", "10.0.0.3", 1},
		{"10.0.0.1", "10.0.0.1", 0},
		{"10.0.0.100", "10.0.0.50", 1},
		{"192.168.1.1", "10.0.0.1", 1},
	}

	for _, tt := range tests {
		got := compareIPs(net.ParseIP(tt.a), net.ParseIP(tt.b))
		if got != tt.want {
			t.Errorf("compareIPs(%s, %s) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestDHCPLeaseManagement(t *testing.T) {
	_, subnet, _ := net.ParseCIDR("10.200.0.0/24")
	gateway := net.ParseIP("10.200.0.1")
	poolStart := net.ParseIP("10.200.0.10")
	poolEnd := net.ParseIP("10.200.0.20")
	dnsAddrs := []net.IP{net.ParseIP("1.1.1.1")}

	server := NewDHCPServer(nil, poolStart, poolEnd, gateway, subnet, dnsAddrs, 3600)

	// Test IP allocation
	mac1, _ := net.ParseMAC("aa:bb:cc:dd:ee:01")
	mac2, _ := net.ParseMAC("aa:bb:cc:dd:ee:02")

	ip1 := server.allocateIP(mac1)
	if ip1 == nil {
		t.Fatal("Expected IP allocation for mac1")
	}
	if ip1.String() != "10.200.0.10" {
		t.Errorf("Expected first IP 10.200.0.10, got %s", ip1)
	}

	ip2 := server.allocateIP(mac2)
	if ip2 == nil {
		t.Fatal("Expected IP allocation for mac2")
	}
	if ip2.String() != "10.200.0.11" {
		t.Errorf("Expected second IP 10.200.0.11, got %s", ip2)
	}

	// Same MAC should get same IP
	ip1Again := server.allocateIP(mac1)
	if ip1Again == nil || !ip1Again.Equal(ip1) {
		t.Errorf("Same MAC should get same IP, got %v, expected %v", ip1Again, ip1)
	}

	// Test release
	server.handleRelease(mac1)

	// After release, MAC should get a new IP
	ip1New := server.allocateIP(mac1)
	if ip1New == nil {
		t.Fatal("Expected IP allocation after release")
	}
	// Should get first available since mac1 released
	if ip1New.String() != "10.200.0.10" {
		t.Errorf("Expected released IP 10.200.0.10, got %s", ip1New)
	}
}

func TestIsInPool(t *testing.T) {
	_, subnet, _ := net.ParseCIDR("10.200.0.0/24")
	gateway := net.ParseIP("10.200.0.1")
	poolStart := net.ParseIP("10.200.0.10")
	poolEnd := net.ParseIP("10.200.0.20")
	dnsAddrs := []net.IP{net.ParseIP("1.1.1.1")}

	server := NewDHCPServer(nil, poolStart, poolEnd, gateway, subnet, dnsAddrs, 3600)

	tests := []struct {
		ip  string
		ins bool
	}{
		{"10.200.0.10", true},
		{"10.200.0.15", true},
		{"10.200.0.20", true},
		{"10.200.0.1", false},   // Gateway, outside pool
		{"10.200.0.21", false},  // Above pool
		{"10.200.0.9", false},   // Below pool
		{"192.168.1.1", false},  // Different subnet
	}

	for _, tt := range tests {
		got := server.isInPool(net.ParseIP(tt.ip))
		if got != tt.ins {
			t.Errorf("isInPool(%s) = %v, want %v", tt.ip, got, tt.ins)
		}
	}
}

func TestIPPlusOne(t *testing.T) {
	_, subnet, _ := net.ParseCIDR("10.200.0.0/24")
	gateway := net.ParseIP("10.200.0.1")
	poolStart := net.ParseIP("10.200.0.10")
	poolEnd := net.ParseIP("10.200.0.12")
	dnsAddrs := []net.IP{net.ParseIP("1.1.1.1")}

	server := NewDHCPServer(nil, poolStart, poolEnd, gateway, subnet, dnsAddrs, 3600)

	tests := []struct {
		in     string
		expect string
	}{
		{"10.200.0.10", "10.200.0.11"},
		{"10.200.0.11", "10.200.0.12"},
		{"10.200.0.12", ""}, // End of pool
	}

	for _, tt := range tests {
		ip := net.ParseIP(tt.in)
		got := server.ipPlusOne(ip)
		if tt.expect == "" {
			if got != nil {
				t.Errorf("ipPlusOne(%s) = %s, want nil (end of pool)", tt.in, got)
			}
		} else {
			if got == nil || got.String() != tt.expect {
				t.Errorf("ipPlusOne(%s) = %s, want %s", tt.in, got, tt.expect)
			}
		}
	}
}
