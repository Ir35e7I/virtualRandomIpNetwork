// Package diagnostic provides system diagnostics for VRIN.
package diagnostic

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Check represents a single diagnostic check.
type Check struct {
	Name   string
	Status Status
	Detail string
}

// Status represents the result of a diagnostic check.
type Status int

const (
	StatusPass Status = iota
	StatusWarn
	StatusFail
	StatusSkip
)

func (s Status) String() string {
	switch s {
	case StatusPass:
		return "✅"
	case StatusWarn:
		return "⚠️"
	case StatusFail:
		return "❌"
	default:
		return "?"
	}
}

// Result holds all diagnostic check results.
type Result struct {
	Checks   []Check
	Duration time.Duration
	AllPass  bool
}

// Run executes all diagnostic checks.
func Run() *Result {
	start := time.Now()
	var checks []Check

	checks = append(checks, checkOS())
	checks = append(checks, checkRoot())
	checks = append(checks, checkTUNModule())
	checks = append(checks, checkTUNDevice())
	checks = append(checks, checkIPTables())
	checks = append(checks, checkIPRoute2())
	checks = append(checks, checkProtonVPNCLI())
	checks = append(checks, checkBash())
	checks = append(checks, checkNetworkConnectivity())
	checks = append(checks, checkDNSResolution())

	allPass := true
	for _, c := range checks {
		if c.Status == StatusFail {
			allPass = false
		}
	}

	return &Result{
		Checks:   checks,
		Duration: time.Since(start),
		AllPass:  allPass,
	}
}

func checkOS() Check {
	name := "OS Support"
	switch runtime.GOOS {
	case "linux":
		return Check{Name: name, Status: StatusPass, Detail: "Linux ✅"}
	case "darwin":
		return Check{Name: name, Status: StatusPass, Detail: "macOS ✅"}
	case "windows":
		return Check{Name: name, Status: StatusWarn, Detail: "Windows ⚠️ (limited NAT support)"}
	default:
		return Check{Name: name, Status: StatusFail, Detail: fmt.Sprintf("%s ❌ (unsupported)", runtime.GOOS)}
	}
}

func checkRoot() Check {
	name := "Root/Admin Access"
	switch runtime.GOOS {
	case "linux", "darwin":
		if os.Geteuid() == 0 {
			return Check{Name: name, Status: StatusPass, Detail: "Running as root ✅"}
		}
		return Check{Name: name, Status: StatusFail, Detail: "Not running as root ❌ (required for TUN/NAT)"}
	case "windows":
		return Check{Name: name, Status: StatusWarn, Detail: "Run as Administrator ⚠️"}
	}
	return Check{Name: name, Status: StatusWarn, Detail: "Unknown"}
}

func checkTUNModule() Check {
	name := "TUN Kernel Module"
	if runtime.GOOS != "linux" {
		return Check{Name: name, Status: StatusSkip, Detail: "Not applicable"}
	}
	if _, err := os.Stat("/proc/modules"); err == nil {
		data, err := os.ReadFile("/proc/modules")
		if err == nil && strings.Contains(string(data), "tun") {
			return Check{Name: name, Status: StatusPass, Detail: "tun module loaded ✅"}
		}
	}
	// Try modprobe
	if err := exec.Command("modprobe", "tun").Run(); err == nil {
		return Check{Name: name, Status: StatusPass, Detail: "tun module loaded via modprobe ✅"}
	}
	return Check{Name: name, Status: StatusFail, Detail: "tun module not found ❌ (try: modprobe tun)"}
}

func checkTUNDevice() Check {
	name := "TUN Device (/dev/net/tun)"
	if runtime.GOOS != "linux" {
		return Check{Name: name, Status: StatusSkip, Detail: "Not applicable"}
	}
	if _, err := os.Stat("/dev/net/tun"); err == nil {
		return Check{Name: name, Status: StatusPass, Detail: "/dev/net/tun exists ✅"}
	}
	return Check{Name: name, Status: StatusFail, Detail: "/dev/net/tun not found ❌ (mkdir -p /dev/net && mknod /dev/net/tun c 10 200)"}
}

func checkIPTables() Check {
	name := "iptables"
	if runtime.GOOS != "linux" {
		return Check{Name: name, Status: StatusSkip, Detail: "Not applicable"}
	}
	if _, err := exec.LookPath("iptables"); err == nil {
		out, _ := exec.Command("iptables", "--version").CombinedOutput()
		return Check{Name: name, Status: StatusPass, Detail: fmt.Sprintf("Found: %s ✅", strings.TrimSpace(string(out)))}
	}
	return Check{Name: name, Status: StatusFail, Detail: "iptables not found ❌ (apt install iptables)"}
}

func checkIPRoute2() Check {
	name := "ip (iproute2)"
	if runtime.GOOS != "linux" {
		return Check{Name: name, Status: StatusSkip, Detail: "Not applicable"}
	}
	if _, err := exec.LookPath("ip"); err == nil {
		out, _ := exec.Command("ip", "--version").CombinedOutput()
		return Check{Name: name, Status: StatusPass, Detail: fmt.Sprintf("Found: %s ✅", strings.TrimSpace(string(out)))}
	}
	return Check{Name: name, Status: StatusFail, Detail: "ip not found ❌ (apt install iproute2)"}
}

func checkProtonVPNCLI() Check {
	name := "ProtonVPN CLI"
	paths := []string{"protonvpn-cli", "protonvpn"}
	for _, p := range paths {
		if path, err := exec.LookPath(p); err == nil {
			return Check{Name: name, Status: StatusPass, Detail: fmt.Sprintf("Found: %s ✅", path)}
		}
	}
	return Check{Name: name, Status: StatusFail, Detail: "ProtonVPN CLI not found ❌ (install from protonvpn.com)"}
}

func checkBash() Check {
	name := "bash"
	if _, err := exec.LookPath("bash"); err == nil {
		return Check{Name: name, Status: StatusPass, Detail: "Found ✅"}
	}
	return Check{Name: name, Status: StatusWarn, Detail: "bash not found ⚠️ (scripts need it)"}
}

func checkNetworkConnectivity() Check {
	name := "Network Connectivity"
	timeout := 5 * time.Second
	conn, err := net.DialTimeout("tcp", "1.1.1.1:443", timeout)
	if err == nil {
		conn.Close()
		return Check{Name: name, Status: StatusPass, Detail: "Internet reachable (1.1.1.1:443) ✅"}
	}
	conn, err = net.DialTimeout("tcp", "8.8.8.8:443", timeout)
	if err == nil {
		conn.Close()
		return Check{Name: name, Status: StatusPass, Detail: "Internet reachable (8.8.8.8:443) ✅"}
	}
	return Check{Name: name, Status: StatusFail, Detail: fmt.Sprintf("No internet connectivity ❌ (%v)", err)}
}

func checkDNSResolution() Check {
	name := "DNS Resolution"
	_, err := net.LookupHost("google.com")
	if err == nil {
		return Check{Name: name, Status: StatusPass, Detail: "DNS working (google.com resolved) ✅"}
	}
	_, err = net.LookupHost("cloudflare.com")
	if err == nil {
		return Check{Name: name, Status: StatusPass, Detail: "DNS working (cloudflare.com resolved) ✅"}
	}
	return Check{Name: name, Status: StatusWarn, Detail: fmt.Sprintf("DNS resolution failed ⚠️ (%v)", err)}
}

// Print prints the diagnostic results in a formatted way.
func (r *Result) Print() {
	fmt.Println()
	fmt.Println("  ╔══════════════════════════════════════════╗")
	fmt.Println("  ║        VRIN System Diagnostics           ║")
	fmt.Println("  ╚══════════════════════════════════════════╝")
	fmt.Println()

	for _, check := range r.Checks {
		if check.Status == StatusSkip {
			fmt.Printf("  %s %s\n", "⏭️", check.Name)
			continue
		}
		fmt.Printf("  %s %s\n", check.Status, check.Name)
		if check.Detail != "" {
			fmt.Printf("    %s\n", check.Detail)
		}
	}

	fmt.Println()
	fmt.Printf("  Duration: %s\n", r.Duration.Round(time.Millisecond))

	if r.AllPass {
		fmt.Println()
		fmt.Println("  ✅ All checks passed — VRIN is ready to run!")
	} else {
		fmt.Println()
		fmt.Println("  ❌ Some checks failed. Fix the issues above before running VRIN.")
	}
	fmt.Println()
}
