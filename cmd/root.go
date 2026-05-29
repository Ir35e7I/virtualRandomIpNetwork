// Package cmd implements the CLI commands for VRIN.
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/r35e7/virtualRandomIpNetwork/internal/config"
	"github.com/r35e7/virtualRandomIpNetwork/internal/diagnostic"
	"github.com/r35e7/virtualRandomIpNetwork/internal/health"
	"github.com/r35e7/virtualRandomIpNetwork/internal/history"
	"github.com/r35e7/virtualRandomIpNetwork/internal/lock"
	"github.com/r35e7/virtualRandomIpNetwork/internal/notify"
	"github.com/r35e7/virtualRandomIpNetwork/internal/vpn"
	"github.com/r35e7/virtualRandomIpNetwork/internal/webhook"
	"github.com/spf13/cobra"
)

var (
	cfgFile  string
	verbose  bool
	jsonOut  bool
	dryRun   bool
	logFile  string
	logLevel = new(slog.LevelVar)

	// Version is set at build time via -ldflags in cmd/vrin/main.go.
	Version = "dev"
)

// Global component instances (set during start, accessed by stop/status).
var (
	runningApp  *App
	runningMu   sync.Mutex
	globalPID   *lock.PIDFile
)

// App holds the application state for the VRIN service.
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

	// Extra components
	Notifier       *notify.Notifier
	WebhookClient  *webhook.Client
	HistoryStore   *history.Store

	// Factories for dependency injection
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

func tunName(t TUNInterface) string {
	return t.InterfaceName()
}

// rootCmd represents the base command.
var rootCmd = &cobra.Command{
	Use:     "vrin",
	Short:   "Virtual Random IP Network — virtual network with automatic VPN IP rotation",
	Version: Version,
	Long: `VRIN (Virtual Random IP Network) creates a virtual network interface
with DHCP server and automatically rotates your public IP through ProtonVPN.

Features:
  • Virtual TUN interface with DHCP server
  • Automatic IP rotation through ProtonVPN
  • Kill switch for security during rotation
  • Health monitoring and IP verification
  • Desktop notifications on IP change
  • Webhooks for IP rotation callbacks
  • Rotation history tracking
  • Stealth mode with randomized rotation intervals
  • Cross-platform (Linux, macOS, Windows)`,

	// Persistent pre-run: init logging
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return initLogging()
	},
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
  vrin start --verbose
  vrin start --dry-run		# Show what would be done without executing
  vrin start --log-file /tmp/vrin.log`,
	RunE: func(cmd *cobra.Command, args []string) error {
		app := NewApp()
		runningMu.Lock()
		runningApp = app
		runningMu.Unlock()
		return app.Start(cmd.Context())
	},
}

// stopCmd represents the 'stop' command.
var stopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the virtual network and VPN",
	Long:  `Disconnects from ProtonVPN, stops IP rotation, and removes the TUN interface.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		runningMu.Lock()
		app := runningApp
		runningMu.Unlock()
		if app == nil {
			return fmt.Errorf("VRIN is not running")
		}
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

// doctorCmd represents the 'doctor' command.
var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Run system diagnostics",
	Long: `Check that all prerequisites are met:
  • OS support
  • Root/admin access
  • TUN kernel module and device
  • iptables and iproute2 (Linux)
  • ProtonVPN CLI availability
  • Network connectivity and DNS`,
	RunE: func(cmd *cobra.Command, args []string) error {
		result := diagnostic.Run()
		if jsonOut {
			return printJSON(result)
		}
		result.Print()
		return nil
	},
}

// historyCmd represents the 'history' command.
var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "Show IP rotation history",
	Long:  `Display a list of past IP rotation events with timestamps, IPs, and servers.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runHistory()
	},
}

// statsCmd represents the 'stats' command.
var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show rotation statistics",
	Long:  `Display aggregated statistics about IP rotations, servers used, and success rates.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runStats()
	},
}

// installServiceCmd installs a systemd service for VRIN.
var installServiceCmd = &cobra.Command{
	Use:   "install-service",
	Short: "Install VRIN as a systemd service",
	Long: `Creates a systemd unit file for VRIN so it runs as a background service.

This command requires root privileges.

Example:
  sudo vrin install-service
  sudo systemctl start vrin
  sudo systemctl enable vrin   # Auto-start on boot`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInstallService()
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
    vrin completion bash > /etc/bash_completion.d/vrin

  Zsh:
    source <(vrin completion zsh)
    vrin completion zsh > "${fpath[1]}/_vrin"

  Fish:
    vrin completion fish > ~/.config/fish/completions/vrin.fish

  PowerShell:
    vrin completion powershell > vrin.ps1`,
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

var configValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate configuration file",
	Long:  `Check the configuration for errors, missing fields, and invalid values.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigValidate()
	},
}

var configBackupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Backup the configuration file",
	Long:  `Create a timestamped backup of the current configuration file.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigBackup()
	},
}

var configRestoreCmd = &cobra.Command{
	Use:   "restore [backup-file]",
	Short: "Restore a configuration from backup",
	Long:  `Restore a previously backed up configuration file. List available backups with 'vrin config backup-list'.`,
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		backupFile := ""
		if len(args) > 0 {
			backupFile = args[0]
		}
		return runConfigRestore(backupFile)
	},
}

var configBackupListCmd = &cobra.Command{
	Use:   "backup-list",
	Short: "List available config backups",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigBackupList()
	},
}

var configWizardCmd = &cobra.Command{
	Use:   "wizard",
	Short: "Interactive configuration wizard",
	Long:  `Step-by-step interactive prompts to configure VRIN without editing YAML.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfigWizard()
	},
}

var configProfileCmd = &cobra.Command{
	Use:   "profile",
	Short: "Manage configuration profiles",
}

var configProfileListCmd = &cobra.Command{
	Use:   "list",
	Short: "List saved profiles",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProfileList()
	},
}

var configProfileSaveCmd = &cobra.Command{
	Use:   "save <name>",
	Short: "Save current config as a profile",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return config.SaveProfile(args[0], config.DefaultConfig())
	},
}

var configProfileLoadCmd = &cobra.Command{
	Use:   "load <name>",
	Short: "Load a profile as the active config",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.LoadProfile(args[0])
		if err != nil {
			return err
		}
		cfgFile := getConfigPath()
		if err := cfg.Save(cfgFile); err != nil {
			return fmt.Errorf("saving profile as config: %w", err)
		}
		fmt.Printf("✅ Profile %q loaded and saved as active config\n", args[0])
		return nil
	},
}

var configProfileDeleteCmd = &cobra.Command{
	Use:   "delete <name>",
	Short: "Delete a saved profile",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return config.DeleteProfile(args[0])
	},
}

// Alias commands for convenience
var upCmd = &cobra.Command{
	Use:   "up",
	Short: "Alias for 'start'",
	RunE:  startCmd.RunE,
}

var downCmd = &cobra.Command{
	Use:   "down",
	Short: "Alias for 'stop'",
	RunE:  stopCmd.RunE,
}

var ipCmd = &cobra.Command{
	Use:   "ip",
	Short: "Show current public IP and VPN status",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runIP()
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	logHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})
	slog.SetDefault(slog.New(logHandler))

	// Global flags
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default ~/.vrin/config.yaml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&jsonOut, "json", false, "output in JSON format")
	rootCmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "show what would be done without executing")
	rootCmd.PersistentFlags().StringVar(&logFile, "log-file", "", "log to file (default: stderr only)")

	// Commands
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(rotateCmd)
	rootCmd.AddCommand(doctorCmd)
	rootCmd.AddCommand(historyCmd)
	rootCmd.AddCommand(statsCmd)
	rootCmd.AddCommand(installServiceCmd)
	rootCmd.AddCommand(completionCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(upCmd)
	rootCmd.AddCommand(downCmd)
	rootCmd.AddCommand(ipCmd)

	// Config subcommands
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configValidateCmd)
	configCmd.AddCommand(configBackupCmd)
	configCmd.AddCommand(configBackupListCmd)
	configCmd.AddCommand(configRestoreCmd)
	configCmd.AddCommand(configWizardCmd)
	configCmd.AddCommand(configProfileCmd)

	configProfileCmd.AddCommand(configProfileListCmd)
	configProfileCmd.AddCommand(configProfileSaveCmd)
	configProfileCmd.AddCommand(configProfileLoadCmd)
	configProfileCmd.AddCommand(configProfileDeleteCmd)
}

// initLogging sets up logging based on flags.
func initLogging() error {
	if verbose {
		logLevel.Set(slog.LevelDebug)
	}

	if logFile != "" {
		dir := filepath.Dir(logFile)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating log directory: %w", err)
		}
		f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return fmt.Errorf("opening log file: %w", err)
		}
		// Write to both file and stderr
		multiWriter := io.MultiWriter(os.Stderr, f)
		logHandler := slog.NewTextHandler(multiWriter, &slog.HandlerOptions{Level: logLevel})
		slog.SetDefault(slog.New(logHandler))
	}

	return nil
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

	// Dry run mode
	if dryRun {
		return a.dryRunStart()
	}

	// PID file singleton
	pidPath := filepath.Join(config.DefaultConfigDir, "vrin.pid")
	pid, err := lock.NewPIDFile(pidPath)
	if err != nil {
		return err
	}
	globalPID = pid

	slog.Info("Starting VRIN — Virtual Random IP Network")

	// Load configuration
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	a.Config = cfg

	// Initialize extra components
	a.Notifier = notify.New(cfg.Notify.Enabled)
	a.WebhookClient = webhook.New(cfg.Webhook.URL, Version)
	a.HistoryStore = history.New(config.DefaultConfigDir, 1000)
	a.HistoryStore.Load() // Load existing history

	// Notify start
	if cfg.Notify.OnStartStop {
		a.Notifier.Notify("VRIN Starting", "Virtual network initializing...")
	}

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
			cfg.VPN.Rotation.Stealth,
			cfg.VPN.Rotation.Countries,
			cfg.VPN.Rotation.Features,
		)
		a.Rotator = rotator

		// Set up rotation callbacks
		rotator.SetOnRotate(func(oldIP, newIP, server string) {
			// Desktop notification
			if cfg.Notify.OnRotation {
				a.Notifier.NotifyIPChange(oldIP, newIP, server)
			}
			// Webhook
			if cfg.Webhook.Enabled {
				if err := a.WebhookClient.Send(oldIP, newIP, server); err != nil {
					slog.Warn("Webhook send failed", "error", err)
				}
			}
			// History
			a.HistoryStore.RecordRotation(oldIP, newIP, server, 0)
		})

		rotator.SetOnError(func(err error) {
			if cfg.Notify.OnError {
				a.Notifier.NotifyError(err)
			}
			a.HistoryStore.RecordFailure("", "")
		})

		// Stealth mode: use randomized interval from config
		if cfg.VPN.Rotation.Stealth {
			rotator.SetGetInterval(func() time.Duration {
			return cfg.VPN.Rotation.GetEffectiveInterval()
		})
		}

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

	if cfg.Notify.OnStartStop {
		a.Notifier.Notify("VRIN Running", "Virtual network is active")
	}

	// Wait for shutdown signal
	slog.Info("VRIN is running. Press Ctrl+C to stop.")
	printBanner(cfg)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	slog.Info("Shutting down VRIN...")
	return a.Stop()
}

// dryRunStart shows what would be done without executing anything.
func (a *App) dryRunStart() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN — Dry Run Mode (no changes made)")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Println()
	fmt.Printf("  Config file:      %s\n", getConfigPath())
	fmt.Printf("  Interface:        %s (%s)\n", cfg.Network.InterfaceName, cfg.Network.Subnet)
	fmt.Printf("  Gateway:          %s\n", cfg.Network.GatewayIP)
	fmt.Printf("  DHCP Pool:        %s - %s\n", cfg.Network.DHCPRange.Start, cfg.Network.DHCPRange.End)
	fmt.Printf("  DNS Servers:      %s\n", strings.Join(cfg.Network.DNSServers, ", "))
	fmt.Printf("  VPN Provider:     %s\n", cfg.VPN.Provider)
	fmt.Printf("  Rotation:         every %s", cfg.VPN.Rotation.Interval)
	if cfg.VPN.Rotation.Stealth {
		fmt.Printf(" (stealth mode)")
	}
	fmt.Println()
	if cfg.VPN.KillSwitch {
		fmt.Println("  Kill Switch:      enabled")
	}
	if cfg.Webhook.Enabled && cfg.Webhook.URL != "" {
		fmt.Printf("  Webhook:          %s\n", cfg.Webhook.URL)
	}
	if cfg.Notify.Enabled {
		fmt.Println("  Notifications:    enabled")
	}
	fmt.Println()
	fmt.Println("  Commands that would be executed:")
	fmt.Println("    1. Create TUN interface and assign IP")
	fmt.Println("    2. Set up NAT/masquerading")
	fmt.Println("    3. Start DHCP server on virtual network")
	fmt.Println("    4. Connect to ProtonVPN")
	fmt.Println("    5. Start IP rotation loop")
	fmt.Println("    6. Start health monitoring")
	fmt.Println()
	fmt.Println("  ✅ Dry run complete — no changes were made.")
	fmt.Println()

	return nil
}

// Stop gracefully shuts down all VRIN services.
func (a *App) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.Running && a.TUN == nil && a.Rotator == nil && a.DHCP == nil {
		return nil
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

	// Release PID file
	if globalPID != nil {
		globalPID.Close()
		globalPID = nil
	}

	if a.Config != nil && a.Config.Notify.OnStartStop && a.Notifier != nil {
		a.Notifier.Notify("VRIN Stopped", "Virtual network shut down")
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

	client := vpn.NewProtonVPN(cfg.VPN.KillSwitch)
	status, err := client.Status()

	// Build status data
	type statusData struct {
		VPN struct {
			Connected bool   `json:"connected"`
			Server    string `json:"server,omitempty"`
			IP        string `json:"ip,omitempty"`
			Country   string `json:"country,omitempty"`
		} `json:"vpn"`
		Config struct {
			Interface string `json:"interface"`
			Subnet    string `json:"subnet"`
			DHCPStart string `json:"dhcp_start"`
			DHCPEnd   string `json:"dhcp_end"`
			Rotation  string `json:"rotation"`
		} `json:"config"`
	}

	data := statusData{}
	if err == nil && status != nil {
		data.VPN.Connected = status.Connected
		data.VPN.Server = status.Server
		data.VPN.IP = status.IP
		data.VPN.Country = status.Country
	}
	data.Config.Interface = cfg.Network.InterfaceName
	data.Config.Subnet = cfg.Network.Subnet
	data.Config.DHCPStart = cfg.Network.DHCPRange.Start
	data.Config.DHCPEnd = cfg.Network.DHCPRange.End
	data.Config.Rotation = cfg.VPN.Rotation.Interval.String()

	if jsonOut {
		return printJSON(data)
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN — Virtual Random IP Network Status")
	fmt.Println("═══════════════════════════════════════════")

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

	fmt.Printf("\n  Config:")
	fmt.Printf("\n    Interface:  %s (%s)", cfg.Network.InterfaceName, cfg.Network.Subnet)
	fmt.Printf("\n    DHCP Pool:  %s - %s", cfg.Network.DHCPRange.Start, cfg.Network.DHCPRange.End)
	fmt.Printf("\n    Rotation:   every %s", cfg.VPN.Rotation.Interval)
	if cfg.VPN.Rotation.Stealth {
		fmt.Printf(" (stealth)")
	}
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
		cfg.VPN.Rotation.Stealth,
		cfg.VPN.Rotation.Countries,
		cfg.VPN.Rotation.Features,
	)

	rotator.OnRotate = func(oldIP, newIP, server string) {
		if cfg.Webhook.Enabled {
			wc := webhook.New(cfg.Webhook.URL, Version)
			wc.Send(oldIP, newIP, server)
		}
		if jsonOut {
			printJSON(map[string]string{
				"event":    "rotation",
				"old_ip":   oldIP,
				"new_ip":   newIP,
				"server":   server,
				"status":   "ok",
			})
		} else {
			fmt.Printf("✅ IP rotated: %s → %s (server: %s)\n", oldIP, newIP, server)
		}
	}

	if err := rotator.ForceRotate(); err != nil {
		if jsonOut {
			return printJSON(map[string]string{"event": "rotation", "status": "error", "error": err.Error()})
		}
		return err
	}

	return nil
}

// runIP shows the current public IP.
func runIP() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	client := vpn.NewProtonVPN(cfg.VPN.KillSwitch)
	status, err := client.Status()

	if jsonOut {
		data := map[string]interface{}{
			"ip":      "",
			"server":  "",
			"country": "",
			"connected": false,
		}
		if err == nil && status != nil {
			data["ip"] = status.IP
			data["server"] = status.Server
			data["country"] = status.Country
			data["connected"] = status.Connected
		}
		return printJSON(data)
	}

	if err != nil || status == nil || !status.Connected {
		fmt.Println("❌ Not connected to VPN")
		return nil
	}

	fmt.Printf("  IP:       %s\n", status.IP)
	if status.Server != "" {
		fmt.Printf("  Server:   %s\n", status.Server)
	}
	if status.Country != "" {
		fmt.Printf("  Country:  %s\n", status.Country)
	}
	return nil
}

// runHistory displays rotation history.
func runHistory() error {
	store := history.New(config.DefaultConfigDir, 1000)
	if err := store.Load(); err != nil {
		slog.Warn("Failed to load history", "error", err)
	}

	events := store.RecentEvents(20)

	if jsonOut {
		return printJSON(events)
	}

	if len(events) == 0 {
		fmt.Println("No rotation history yet.")
		return nil
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN — Rotation History (last 20)")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Println()

	for i, e := range events {
		status := "✅"
		if !e.Success {
			status = "❌"
		}
		t, _ := time.Parse(time.RFC3339, e.Timestamp)
		fmt.Printf("  %d. %s %s\n", i+1, status, t.Format("2006-01-02 15:04:05"))
		if e.Success {
			fmt.Printf("     %s → %s\n", e.OldIP, e.NewIP)
		}
		if e.Server != "" {
			fmt.Printf("     Server: %s\n", e.Server)
		}
		if e.Duration != "" {
			fmt.Printf("     Duration: %s\n", e.Duration)
		}
		fmt.Println()
	}

	return nil
}

// runStats displays rotation statistics.
func runStats() error {
	store := history.New(config.DefaultConfigDir, 1000)
	store.Load()

	stats := store.GetStats("", "")

	if jsonOut {
		return printJSON(stats)
	}

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN — Rotation Statistics")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Printf("\n  Total Rotations:  %d\n", stats.TotalRotations)
	fmt.Printf("  Successful:       %d\n", stats.Successful)
	fmt.Printf("  Failed:           %d\n", stats.Failed)
	if stats.TotalRotations > 0 {
		fmt.Printf("  Success Rate:     %.1f%%\n", float64(stats.Successful)/float64(stats.TotalRotations)*100)
	}
	if stats.MostUsedServer != "" {
		fmt.Printf("  Most Used Server: %s\n", stats.MostUsedServer)
	}
	if stats.AverageDuration != "" {
		fmt.Printf("  Avg Duration:     %s\n", stats.AverageDuration)
	}
	if stats.FirstRotation != "" {
		t, _ := time.Parse(time.RFC3339, stats.FirstRotation)
		fmt.Printf("  First Rotation:   %s\n", t.Format("2006-01-02 15:04:05"))
	}
	if stats.LastRotation != "" {
		t, _ := time.Parse(time.RFC3339, stats.LastRotation)
		fmt.Printf("  Last Rotation:    %s\n", t.Format("2006-01-02 15:04:05"))
	}
	fmt.Println("\n═══════════════════════════════════════════")

	return nil
}

// runConfigInit creates a default configuration file.
func runConfigInit() error {
	cfg := config.DefaultConfig()
	path := getConfigPath()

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

	if jsonOut {
		return printJSON(cfg)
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
	fmt.Printf("\n    Stealth Mode:   %v", cfg.VPN.Rotation.Stealth)
	if len(cfg.VPN.Rotation.Countries) > 0 {
		fmt.Printf("\n    Countries:      %s", strings.Join(cfg.VPN.Rotation.Countries, ", "))
	}

	fmt.Printf("\n\nNotifications:")
	fmt.Printf("\n  Enabled:          %v", cfg.Notify.Enabled)
	fmt.Printf("\n  On Rotation:      %v", cfg.Notify.OnRotation)
	fmt.Printf("\n  On Error:         %v", cfg.Notify.OnError)

	fmt.Printf("\n\nWebhook:")
	fmt.Printf("\n  Enabled:          %v", cfg.Webhook.Enabled)
	if cfg.Webhook.URL != "" {
		fmt.Printf("\n  URL:              %s", cfg.Webhook.URL)
	}

	fmt.Printf("\n\nHealth:")
	fmt.Printf("\n  Check Interval:  %s", cfg.Health.CheckInterval)
	fmt.Printf("\n  Verify URL:      %s", cfg.Health.VerifyURL)
	fmt.Printf("\n  Timeout:         %s", cfg.Health.Timeout)
	fmt.Println("\n═══════════════════════════════════════════")

	return nil
}

// runConfigValidate validates the configuration.
func runConfigValidate() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		if jsonOut {
			return printJSON(map[string]interface{}{
				"valid": false,
				"error": err.Error(),
			})
		}
		fmt.Printf("❌ Configuration is invalid:\n  %v\n", err)
		return nil
	}

	if jsonOut {
		return printJSON(map[string]interface{}{"valid": true})
	}
	fmt.Println("✅ Configuration is valid!")
	return nil
}

// runConfigBackup creates a backup of the current config.
func runConfigBackup() error {
	path := getConfigPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("config file not found at %s", path)
	}

	backupDir := filepath.Join(config.DefaultConfigDir, "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return fmt.Errorf("creating backup directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("config_%s.yaml", timestamp))

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config: %w", err)
	}
	if err := os.WriteFile(backupPath, data, 0644); err != nil {
		return fmt.Errorf("writing backup: %w", err)
	}

	fmt.Printf("✅ Configuration backed up to: %s\n", backupPath)
	return nil
}

// runConfigRestore restores a config from backup.
func runConfigRestore(backupFile string) error {
	backupDir := filepath.Join(config.DefaultConfigDir, "backups")

	if backupFile == "" {
		// Find most recent backup
		entries, err := os.ReadDir(backupDir)
		if err != nil {
			return fmt.Errorf("reading backup directory: %w", err)
		}
		if len(entries) == 0 {
			return fmt.Errorf("no backups found in %s", backupDir)
		}
		// Get most recent
		var newest os.FileInfo
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				continue
			}
			if newest == nil || info.ModTime().After(newest.ModTime()) {
				newest = info
			}
		}
		if newest != nil {
			backupFile = filepath.Join(backupDir, newest.Name())
		} else {
			return fmt.Errorf("no valid backups found")
		}
	}

	data, err := os.ReadFile(backupFile)
	if err != nil {
		return fmt.Errorf("reading backup file: %w", err)
	}

	path := getConfigPath()
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	fmt.Printf("✅ Configuration restored from: %s\n", backupFile)
	return nil
}

// runConfigBackupList lists available backups.
func runConfigBackupList() error {
	backupDir := filepath.Join(config.DefaultConfigDir, "backups")
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("No backups found.")
			return nil
		}
		return fmt.Errorf("reading backup directory: %w", err)
	}

	if len(entries) == 0 {
		fmt.Println("No backups found.")
		return nil
	}

	fmt.Println("Available config backups:")
	fmt.Println()
	for _, e := range entries {
		info, _ := e.Info()
		if info != nil {
			fmt.Printf("  📄 %s  (%s, %s)\n",
				e.Name(),
				info.ModTime().Format("2006-01-02 15:04:05"),
				formatSize(info.Size()),
			)
		} else {
			fmt.Printf("  📄 %s\n", e.Name())
		}
	}
	fmt.Println()
	fmt.Printf("Restore with: vrin config restore <filename>\n")

	return nil
}

// runConfigWizard runs an interactive configuration wizard.
func runConfigWizard() error {
	cfg := config.DefaultConfig()

	fmt.Println("═══════════════════════════════════════════")
	fmt.Println("  VRIN Configuration Wizard")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Println()
	fmt.Println("  Let's set up your virtual network step by step.")
	fmt.Println("  (Press Enter to accept defaults)")
	fmt.Println()

	// Network settings
	subnetQ := &survey.Input{
		Message: "Virtual network subnet:",
		Default: cfg.Network.Subnet,
		Help:    "CIDR notation, e.g., 10.200.0.0/24",
	}
	survey.AskOne(subnetQ, &cfg.Network.Subnet)

	ifaceQ := &survey.Input{
		Message: "Interface name:",
		Default: cfg.Network.InterfaceName,
		Help:    "Name of the TUN interface, e.g., vrin0",
	}
	survey.AskOne(ifaceQ, &cfg.Network.InterfaceName)

	gatewayQ := &survey.Input{
		Message: "Gateway IP:",
		Default: cfg.Network.GatewayIP,
	}
	survey.AskOne(gatewayQ, &cfg.Network.GatewayIP)

	dhcpStartQ := &survey.Input{
		Message: "DHCP pool start IP:",
		Default: cfg.Network.DHCPRange.Start,
	}
	survey.AskOne(dhcpStartQ, &cfg.Network.DHCPRange.Start)

	dhcpEndQ := &survey.Input{
		Message: "DHCP pool end IP:",
		Default: cfg.Network.DHCPRange.End,
	}
	survey.AskOne(dhcpEndQ, &cfg.Network.DHCPRange.End)

	// VPN settings
	vpnProviderQ := &survey.Select{
		Message: "VPN provider:",
		Options: []string{"protonvpn"},
		Default: "protonvpn",
	}
	survey.AskOne(vpnProviderQ, &cfg.VPN.Provider)

	killSwitchQ := &survey.Confirm{
		Message: "Enable kill switch?",
		Default: cfg.VPN.KillSwitch,
	}
	survey.AskOne(killSwitchQ, &cfg.VPN.KillSwitch)

	rotationEnabledQ := &survey.Confirm{
		Message: "Enable automatic IP rotation?",
		Default: cfg.VPN.Rotation.Enabled,
	}
	survey.AskOne(rotationEnabledQ, &cfg.VPN.Rotation.Enabled)

	if cfg.VPN.Rotation.Enabled {
		intervalQ := &survey.Input{
			Message: "Rotation interval (e.g., 5m, 30m, 1h):",
			Default: "5m",
		}
		var intervalStr string
		survey.AskOne(intervalQ, &intervalStr)
		if d, err := time.ParseDuration(intervalStr); err == nil {
			cfg.VPN.Rotation.Interval = d
		}

		stealthQ := &survey.Confirm{
			Message: "Enable stealth mode (randomized intervals)?",
			Default: false,
			Help:    "Makes rotation timing less predictable",
		}
		survey.AskOne(stealthQ, &cfg.VPN.Rotation.Stealth)
	}

	// Notifications
	notifyQ := &survey.Confirm{
		Message: "Enable desktop notifications?",
		Default: cfg.Notify.Enabled,
	}
	survey.AskOne(notifyQ, &cfg.Notify.Enabled)

	// Webhook
	webhookEnabledQ := &survey.Confirm{
		Message: "Enable webhook on IP rotation?",
		Default: false,
	}
	survey.AskOne(webhookEnabledQ, &cfg.Webhook.Enabled)

	if cfg.Webhook.Enabled {
		webhookURLQ := &survey.Input{
			Message: "Webhook URL:",
			Help:    "HTTP endpoint that receives POST with IP change data",
		}
		survey.AskOne(webhookURLQ, &cfg.Webhook.URL)
	}

	// Save
	path := getConfigPath()
	if err := cfg.Save(path); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	fmt.Println()
	fmt.Println("✅ Configuration saved to:", path)
	fmt.Println("  You can now run 'vrin start' to begin!")
	fmt.Println()

	// Ask if user wants to save as profile
	saveProfile := false
	saveProfileQ := &survey.Confirm{
		Message: "Save this configuration as a profile?",
		Default: false,
	}
	survey.AskOne(saveProfileQ, &saveProfile)

	if saveProfile {
		profileName := ""
		nameQ := &survey.Input{
			Message: "Profile name:",
			Default: "default",
		}
		survey.AskOne(nameQ, &profileName)
		if profileName != "" {
			config.SaveProfile(profileName, cfg)
			fmt.Printf("✅ Profile %q saved!\n", profileName)
		}
	}

	return nil
}

// runProfileList lists saved profiles.
func runProfileList() error {
	profiles := config.ListProfiles()

	if jsonOut {
		return printJSON(profiles)
	}

	if len(profiles) == 0 {
		fmt.Println("No profiles saved.")
		fmt.Println("Use 'vrin config wizard' or 'vrin config profile save <name>' to create one.")
		return nil
	}

	fmt.Println("Saved profiles:")
	fmt.Println()
	for _, p := range profiles {
		fmt.Printf("  📁 %s\n", p.Name)
	}
	fmt.Println()
	fmt.Println("Load with: vrin config profile load <name>")
	return nil
}

// runInstallService installs a systemd service.
func runInstallService() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("installing systemd service requires root (try: sudo vrin install-service)")
	}

	// Find the vrin binary path
	binaryPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding binary path: %w", err)
	}

	unit := fmt.Sprintf(`[Unit]
Description=VRIN — Virtual Random IP Network
Documentation=https://github.com/Ir35e7I/virtualRandomIpNetwork
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s start
ExecStop=%s stop
Restart=on-failure
RestartSec=10
User=root
Group=root
Environment=VRIN_SERVICE=1

[Install]
WantedBy=multi-user.target
`, binaryPath, binaryPath)

	unitPath := "/etc/systemd/system/vrin.service"
	if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("writing systemd unit file: %w", err)
	}

	fmt.Println("✅ Systemd service installed at:", unitPath)
	fmt.Println()
	fmt.Println("To manage the service:")
	fmt.Println("  sudo systemctl daemon-reload")
	fmt.Println("  sudo systemctl start vrin")
	fmt.Println("  sudo systemctl enable vrin   # Start on boot")
	fmt.Println("  sudo systemctl status vrin")
	fmt.Println("  sudo journalctl -u vrin -f   # View logs")
	fmt.Println()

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
		intervalStr := cfg.VPN.Rotation.Interval.String()
		if cfg.VPN.Rotation.Stealth {
			intervalStr += " (stealth)"
		}
		fmt.Printf("  ║  Rotation:   Every %-20s ║\n", intervalStr)
	}
	fmt.Println("  ╚══════════════════════════════════════════╝")
	fmt.Println()
}

// getConfigPath returns the config file path based on flags and defaults.
func getConfigPath() string {
	if cfgFile != "" {
		return cfgFile
	}
	return config.DefaultConfigFile
}

// printJSON prints v as JSON to stdout.
func printJSON(v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling JSON: %w", err)
	}
	fmt.Println(string(data))
	return nil
}

// formatSize formats bytes to human-readable size.
func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
