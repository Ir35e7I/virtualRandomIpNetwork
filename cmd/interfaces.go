// Package cmd — interfaces for testability.
package cmd

import (
	"context"
	"net"
	"time"

	"github.com/r35e7/virtualRandomIpNetwork/internal/network"
	"github.com/r35e7/virtualRandomIpNetwork/internal/vpn"
)

// TUNInterface defines the operations App needs from a TUN interface.
type TUNInterface interface {
	Close() error
	CleanUp() error
	InterfaceName() string
}

// DHCPServer defines the operations App needs from a DHCP server.
type DHCPServer interface {
	Start() error
	Stop() error
}

// RoutingManager defines the operations App needs from a routing manager.
type RoutingManager interface {
	SetupNAT() error
	TeardownNAT() error
}

// VPNClient defines the operations App needs from a VPN client.
type VPNClient interface {
	Connect(server string) error
	Disconnect() error
	Status() (*vpn.ProtonVPNStatus, error)
	Reconnect(server string) error
	EnableKillSwitch() error
	DisableKillSwitch() error
}

// Rotator defines the operations App needs from a rotation manager.
type Rotator interface {
	Start(ctx context.Context) error
	Stop() error
	ForceRotate() error
	SetOnRotate(f func(oldIP, newIP, server string))
	SetOnError(f func(err error))
	SetGetInterval(f func() time.Duration)
}

// NetworkFactory creates network components. Useful for testing with mocks.
type NetworkFactory interface {
	NewTUNInterface(name string, subnet *net.IPNet, gatewayIP net.IP) (TUNInterface, error)
	NewRoutingManager(interfaceName, subnetCIDR string) RoutingManager
	NewDHCPServer(
		tun TUNInterface,
		poolStart, poolEnd net.IP,
		gateway net.IP,
		s *net.IPNet,
		dnsAddrs []net.IP,
		leaseDur time.Duration,
	) DHCPServer
}

// VPNFactory creates VPN components. Useful for testing with mocks.
type VPNFactory interface {
	NewProtonVPN(killSwitch bool) VPNClient
	NewRotationManager(client VPNClient, interval time.Duration, randomServer bool, stealth bool, countries, features []string) Rotator
}

// tunWrapper wraps *network.TUNInterface to add InterfaceName() method.
type tunWrapper struct {
	*network.TUNInterface
}

func (w *tunWrapper) InterfaceName() string {
	return w.TUNInterface.Name
}

// defaultNetworkFactory creates real network components.
type defaultNetworkFactory struct{}

func (f *defaultNetworkFactory) NewTUNInterface(name string, subnet *net.IPNet, gatewayIP net.IP) (TUNInterface, error) {
	realTUN, err := network.NewTUNInterface(name, subnet, gatewayIP)
	if err != nil {
		return nil, err
	}
	return &tunWrapper{TUNInterface: realTUN}, nil
}

func (f *defaultNetworkFactory) NewRoutingManager(interfaceName, subnetCIDR string) RoutingManager {
	return network.NewRoutingManager(interfaceName, subnetCIDR)
}

func (f *defaultNetworkFactory) NewDHCPServer(
	tun TUNInterface,
	poolStart, poolEnd net.IP,
	gateway net.IP,
	s *net.IPNet,
	dnsAddrs []net.IP,
	leaseDur time.Duration,
) DHCPServer {
	return network.NewDHCPServer(nil, poolStart, poolEnd, gateway, s, dnsAddrs, leaseDur)
}

// defaultVPNFactory creates real VPN components.
type defaultVPNFactory struct{}

func (f *defaultVPNFactory) NewProtonVPN(killSwitch bool) VPNClient {
	return vpn.NewProtonVPN(killSwitch)
}

func (f *defaultVPNFactory) NewRotationManager(client VPNClient, interval time.Duration, randomServer bool, stealth bool, countries, features []string) Rotator {
	return vpn.NewRotationManager(client.(*vpn.ProtonVPNClient), interval, randomServer, stealth, countries, features)
}
