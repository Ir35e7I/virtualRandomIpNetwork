// Package cmd implements the CLI commands for VRIN.
package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/r35e7/virtualRandomIpNetwork/internal/config"
	"github.com/r35e7/virtualRandomIpNetwork/internal/health"
	"github.com/r35e7/virtualRandomIpNetwork/internal/vpn"
	"github.com/spf13/cobra"
)

var (
	cfgFile  string
	verbose  bool
	logLevel = new(slog.LevelVar)

	// Version is set at build time via -ldflags in cmd/vrin/main.go.
	Version = "dev"
)

// App holds the application state for the VRIN service.
// This avoids global state and makes the application scalable and testable.
type App struct {
	mu sync.Mutex

	Config     *config.Config
	TUN        TUNInterface
	DHCP       DHCPServer
	Router     RoutingManager
	Client     VPNClient
	Rotator    Rotator
	CancelFunc context.CancelFunc
	Running    bool

	// Factories for dependency injection (used for testing with mocks)
	netFactory NetworkFactory
	vpnFactory VPNFactory
}

// NewApp creates a new App instance with default factories.
func NewApp() *App {
	return &App{
		netFactory: &defaultNetworkFactory{},
		vpnFactory: &defaultVPNFactory{},
	}
}

// tunName extracts the name from a TUNInterface.
func tunName(t TUNInterface) string {
	return t.InterfaceName()
}

// rootCmd represents the base command.
var rootCmd = &cobra.Command{
	Use:   "vrin",
	Short: "Virtual Random IP Network — virtual network with automatic VPN IP rotation",
	Version: Version,
	Long: `VRIN (Virtual Random IP Network) creates a virtual network interface
with DHCP server and automatically rotates your public IP through ProtonVPN.

Features:
  • Virtual TUN interface with DHCP server
  • Automatic IP rotation through ProtonVPN
  • Kill switch for security during rotation
  • Health monitoring and IP verification
  • Cross-platform (Linux, macOS, Windows)`,
}

// startCmd represents the 'start' command.
var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the virtual network and VPN",
	Long: `Creates the virtual TUN interface, starts the DHCP server,
connects to ProtonVPN, and begins automatic IP rotation.

Example:
  vrin start
  vrin start --config /path/to/config.yaml
  vrin start --verbose`,
	RunE: func(cmd *cobra.Command, args []string) error {
		app := NewApp()
		return app.Start(cmd.Context())
	},
}

// stopCmd represents the 'stop' command.
var stopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the virtual network and VPN",
	Long: `Disconnects from ProtonVPN, stops IP rotation,
and removes the TUN interface.

Example:
  vrin stop`,
	RunE: func(cmd *cobra.Command, args []string) error {
		app := NewApp()
		return app.Stop()
	},
}

// statusCmd represents the 'status' command.
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show current VPN and network status",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runStatus()
	},
}

// rotateCmd represents the 'rotate' command.
var rotateCmd = &cobra.Command{
	Use:   "rotate",
	Short: "Force an immediate IP rotation",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runRotate()
	},
}

// completionCmd generates shell completion scripts.
var completionCmd = &cobra.Command{
	Use:   "completion [bash|zsh|fish|powershell]",
	Short: "Generate shell completion script",
	Long: `Generate shell completion script for VRIN.

To load completions:

  Bash:
    source <(vrin completion bash)
    # or persist:
    vrin completion bash > /etc/bash_completion.d/vrin

  Zsh:
    source <(vrin completion zsh)
    # or persist:
    vrin completion zsh > "${fpath[1]}/_vrin"

  Fish:
    vrin completion fish > ~/.config/fish/completions/vrin.fish

  PowerShell:
    vrin completion powershell > vrin.ps1
`,
	DisableFlagsInUseLine: true,
	ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
	Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
	RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "bash":
			return rootCmd.GenBashCompletion(cmd.OutOrStdout())
		case "zsh":
			return rootCmd.GenZshCompletion(cmd.OutOrStdout())
		case "fish":
			return rootCmd.GenFishCompletion(cmd.OutOrStdout(), true)
		case "powershell":
			return rootCmd.GenPowerShellCompletionWithDesc(cmd.OutOrStdout())
		default:
			return fmt.Errorf("unsupported shell: %s (supported: bash, zsh, fish, powershell)", args[0])
		}
	},
}

// configCmd represents the 'config' command group.
var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage VRIN configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize default configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigInit()
	},
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigShow()
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	logHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel,
	})
	slog.SetDefault(slog.New(logHandler))

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default ~/.vrin/config.yaml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")

	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(rotateCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(completionCmd)

	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configShowCmd)
}

// Start initializes and runs the VRIN service.
func (a *App) Start(ctx context.Context) error {
	if verbose {
		logLevel.Set(slog.LevelDebug)
	}

	a.mu.Lock()
	if a.Running {
		a.mu.Unlock()
		return fmt.Errorf("VRIN is already running")
	}
	a.mu.Unlock()

	slog.Info("Starting VRIN — Virtual Random IP Network")

	// Load configuration
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	a.Config = cfg

	// Parse subnet
	subnet, err := cfg.Network.ParseSubnet()
	if err != nil {
		return fmt.Errorf("invalid subnet: %w", err)
	}

	gatewayIP := cfg.Network.GatewayIPAddr()
	if gatewayIP == nil {
		return fmt.Errorf("invalid gateway IP: %s", cfg.Network.GatewayIP)
	}

	// Create TUN interface
	slog.Info("Creating virtual network interface",
		"name", cfg.Network.InterfaceName,
		"subnet", cfg.Network.Subnet,
		"gateway", cfg.Network.GatewayIP,
	)

	tun, err := a.netFactory.NewTUNInterface(cfg.Network.InterfaceName, subnet, gatewayIP)
	if err != nil {
		return fmt.Errorf("creating TUN interface: %w", err)
	}
	a.TUN = tun

	// Set up routing/NAT
	router := a.netFactory.NewRoutingManager(tunName(tun), cfg.Network.Subnet)
	a.Router = router
	if err := router.SetupNAT(); err != nil {
		slog.Warn("NAT setup failed (may need root)", "error", err)
	}

	// Start DHCP server
	dhcpStart := cfg.Network.DHCPRange.DHCPStart()
	dhcpEnd := cfg.Network.DHCPRange.DHCPEnd()

	var dnsAddrs []net.IP
	for _, dns := range cfg.Network.DNSServers {
		if ip := net.ParseIP(dns); ip != nil {
			dnsAddrs = append(dnsAddrs, ip)
		}
	}

	dhcp := a.netFactory.NewDHCPServer(tun, dhcpStart, dhcpEnd, gatewayIP, subnet, dnsAddrs, cfg.Network.LeaseDuration)
	a.DHCP = dhcp
	if err := dhcp.Start(); err != nil {
		a.Stop()
		return fmt.Errorf("starting DHCP server: %w", err)
	}
	slog.Info("DHCP server started",
		"pool", fmt.Sprintf("%s-%s", dhcpStart, dhcpEnd),
	)

	// Initialize ProtonVPN client
	client := a.vpnFactory.NewProtonVPN(cfg.VPN.KillSwitch)
	a.Client = client

	// Connect to VPN
	slog.Info("Connecting to ProtonVPN")
	if err := client.Connect(""); err != nil {
		slog.Warn("Initial VPN connection failed", "error", err)
	}

	// Start IP rotation
	if cfg.VPN.Rotation.Enabled {
		rotator := a.vpnFactory.NewRotationManager(
			client,
			cfg.VPN.Rotation.Interval,
			cfg.VPN.Rotation.RandomServer,
			cfg.VPN.Rotation.Countries,
			cfg.VPN.Rotation.Features,
		)
		a.Rotator = rotator

		ctx, cancel := context.WithCancel(ctx)
		a.CancelFunc = cancel

		if err := rotator.Start(ctx); err != nil {
			slog.Warn("Failed to start IP rotation", "error", err)
		}
	}

	// Start health checker
	checker := health.NewChecker(
		cfg.Health.VerifyURL,
		cfg.Health.Timeout,
		cfg.Health.CheckInterval,
	)

	go checker.Watch(ctx, func(oldIP, newIP string) {
		slog.Info("Public IP changed", "old", oldIP, "new", newIP)
	})

	a.mu.Lock()
	a.Running = true
	a.mu.Unlock()

	// Wait for shutdown signal
	slog.Info("VRIN is running. Press Ctrl+C to stop.")
	printBanner(cfg)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	slog.Info("Shutting down VRIN...")
	return a.Stop()
}

// Stop gracefully shuts down all VRIN services.
func (a *App) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.Running && a.TUN == nil && a.Rotator == nil && a.DHCP == nil {
		return nil // Nothing to stop
	}

	if a.Rotator != nil {
		slog.Info("Stopping IP rotation")
		a.Rotator.Stop()
		a.Rotator = nil
	}

	if a.Client != nil {
		slog.Info("Disconnecting from ProtonVPN")
		a.Client.DisableKillSwitch()
		a.Client.Disconnect()
		a.Client = nil
	}

	if a.DHCP != nil {
		slog.Info("Stopping DHCP server")
		a.DHCP.Stop()
		a.DHCP = nil
	}

	if a.Router != nil {
		slog.Info("Removing NAT rules")
		if err := a.Router.TeardownNAT(); err != nil {
			slog.Warn("NAT teardown error", "error", err)
		}
		a.Router = nil
	}

	a.cleanupTUN()

	if a.CancelFunc != nil {
		a.CancelFunc()
		a.CancelFunc = nil
	}

	a.Running = false
	slog.Info("VRIN stopped successfully")
	return nil
}

func (a *App) cleanupTUN() {
	if a.TUN != nil {
		slog.Info("Removing TUN interface")
		if err := a.TUN.CleanUp(); err != nil {
			slog.Warn("TUN cleanup error", "error", err)
		}
		if err := a.TUN.Close(); err != nil {
			slog.Warn("TUN close error", "error", err)
		}
		a.TUN = nil
	}
}

// runStatus checks and displays the current VPN and rotation status.
func runStatus() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN — Virtual Random IP Network Status")
	fmt.Println("═══════════════════════════════════════════")

	// VPN status
	client := vpn.NewProtonVPN(cfg.VPN.KillSwitch)
	status, err := client.Status()
	if err != nil {
		fmt.Printf("  VPN Status:   ❌ Error: %v\n", err)
	} else if status.Connected {
		fmt.Printf("  VPN Status:   ✅ Connected\n")
		if status.Server != "" {
			fmt.Printf("  Server:       %s\n", status.Server)
		}
		if status.IP != "" {
			fmt.Printf("  IP Address:   %s\n", status.IP)
		}
		if status.Country != "" {
			fmt.Printf("  Country:      %s\n", status.Country)
		}
	} else {
		fmt.Printf("  VPN Status:   ❌ Disconnected\n")
	}

	// Config summary
	fmt.Printf("\n  Config:")
	fmt.Printf("\n    Interface:  %s (%s)", cfg.Network.InterfaceName, cfg.Network.Subnet)
	fmt.Printf("\n    DHCP Pool:  %s - %s", cfg.Network.DHCPRange.Start, cfg.Network.DHCPRange.End)
	fmt.Printf("\n    Rotation:   every %s", cfg.VPN.Rotation.Interval)
	fmt.Println("\n═══════════════════════════════════════════")

	return nil
}

// runRotate forces an immediate IP rotation.
func runRotate() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	client := vpn.NewProtonVPN(cfg.VPN.KillSwitch)
	rotator := vpn.NewRotationManager(
		client,
		cfg.VPN.Rotation.Interval,
		cfg.VPN.Rotation.RandomServer,
		cfg.VPN.Rotation.Countries,
		cfg.VPN.Rotation.Features,
	)

	return rotator.ForceRotate()
}

// runConfigInit creates a default configuration file.
func runConfigInit() error {
	cfg := config.DefaultConfig()
	path := cfgFile
	if path == "" {
		path = config.DefaultConfigFile
	}

	if err := cfg.Save(path); err != nil {
		return fmt.Errorf("creating default config: %w", err)
	}

	fmt.Printf("✅ Default configuration created at: %s\n", path)
	fmt.Println("\nEdit this file to customize your virtual network settings.")
	return nil
}

// runConfigShow displays the current configuration.
func runConfigShow() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN Configuration")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Printf("\nNetwork:")
	fmt.Printf("\n  Subnet:           %s", cfg.Network.Subnet)
	fmt.Printf("\n  Interface:        %s", cfg.Network.InterfaceName)
	fmt.Printf("\n  Gateway:          %s", cfg.Network.GatewayIP)
	fmt.Printf("\n  DHCP Pool:        %s - %s", cfg.Network.DHCPRange.Start, cfg.Network.DHCPRange.End)
	fmt.Printf("\n  Lease Duration:   %s", cfg.Network.LeaseDuration)
	fmt.Printf("\n  DNS Servers:      %s", strings.Join(cfg.Network.DNSServers, ", "))

	fmt.Printf("\n\nVPN:")
	fmt.Printf("\n  Provider:         %s", cfg.VPN.Provider)
	fmt.Printf("\n  Kill Switch:      %v", cfg.VPN.KillSwitch)
	fmt.Printf("\n  Rotation:")
	fmt.Printf("\n    Enabled:        %v", cfg.VPN.Rotation.Enabled)
	fmt.Printf("\n    Interval:       %s", cfg.VPN.Rotation.Interval)
	fmt.Printf("\n    Random Server:  %v", cfg.VPN.Rotation.RandomServer)
	if len(cfg.VPN.Rotation.Countries) > 0 {
		fmt.Printf("\n    Countries:      %s", strings.Join(cfg.VPN.Rotation.Countries, ", "))
	}

	fmt.Printf("\n\nHealth:")
	fmt.Printf("\n  Check Interval:  %s", cfg.Health.CheckInterval)
	fmt.Printf("\n  Verify URL:      %s", cfg.Health.VerifyURL)
	fmt.Printf("\n  Timeout:         %s", cfg.Health.Timeout)
	fmt.Println("\n═══════════════════════════════════════════")

	return nil
}

func printBanner(cfg *config.Config) {
	fmt.Println()
	fmt.Println("  ╔══════════════════════════════════════════╗")
	fmt.Println("  ║       VRIN — Virtual Random IP Network   ║")
	fmt.Println("  ╠══════════════════════════════════════════╣")
	fmt.Printf("  ║  Interface:  %-28s ║\n", cfg.Network.InterfaceName)
	fmt.Printf("  ║  Subnet:     %-28s ║\n", cfg.Network.Subnet)
	fmt.Printf("  ║  DHCP Pool:  %-10s - %-12s ║\n", cfg.Network.DHCPRange.Start, cfg.Network.DHCPRange.End)
	if cfg.VPN.Rotation.Enabled {
		fmt.Printf("  ║  Rotation:   Every %-20s ║\n", cfg.VPN.Rotation.Interval)
	}
	fmt.Println("  ╚══════════════════════════════════════════╝")
	fmt.Println()
}
