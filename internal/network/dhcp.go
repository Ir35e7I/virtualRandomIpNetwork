package network

import (
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"
)

const (
	dhcpServerPort = 67
	dhcpClientPort = 68

	// DHCP message types
	dhcpDiscover = byte(1)
	dhcpOffer    = byte(2)
	dhcpRequest  = byte(3)
	dhcpDecline  = byte(4)
	dhcpAck      = byte(5)
	dhcpNak      = byte(6)
	dhcpRelease  = byte(7)
)

// DHCPOption tags
const (
	optionSubnetMask     = byte(1)
	optionRouter         = byte(3)
	optionDNSServers     = byte(6)
	optionDomainName     = byte(15)
	optionLeaseTime      = byte(51)
	optionDHCPMessageType = byte(53)
	optionServerID       = byte(54)
	optionRenewalTime    = byte(58)
	optionRebindingTime  = byte(59)
)

// Lease represents a DHCP lease.
type Lease struct {
	IP       net.IP
	MAC      net.HardwareAddr
	Expiry   time.Time
	Hostname string
}

// DHCPServer manages IP assignment on the virtual network.
type DHCPServer struct {
	subnet    *net.IPNet
	gateway   net.IP
	poolStart net.IP
	poolEnd   net.IP
	dnsAddrs  []net.IP
	leaseDur  time.Duration

	mu        sync.Mutex
	leases    map[string]*Lease      // MAC -> Lease (confirmed via REQUEST/ACK)
	offers    map[string]net.IP      // MAC -> offered IP (provisional, from DISCOVER/OFFER)
	usedIPs   map[string]string      // IP string -> MAC that holds it
	iface     *TUNInterface
	conn      *net.UDPConn
	stopCh    chan struct{}
}

// NewDHCPServer creates a new DHCP server for the virtual network.
func NewDHCPServer(tun *TUNInterface, poolStart, poolEnd net.IP, gateway net.IP, subnet *net.IPNet, dnsAddrs []net.IP, leaseDur time.Duration) *DHCPServer {
	return &DHCPServer{
		subnet:    subnet,
		gateway:   gateway,
		poolStart: poolStart,
		poolEnd:   poolEnd,
		dnsAddrs:  dnsAddrs,
		leaseDur:  leaseDur,
		leases:    make(map[string]*Lease),
		offers:    make(map[string]net.IP),
		usedIPs:   make(map[string]string),
		iface:     tun,
		stopCh:    make(chan struct{}),
	}
}

// Start begins the DHCP server loop.
func (s *DHCPServer) Start() error {
	addr := &net.UDPAddr{
		IP:   s.gateway,
		Port: dhcpServerPort,
	}

	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		// Try listening on all interfaces if specific IP fails
		addr.IP = net.IPv4zero
		conn, err = net.ListenUDP("udp4", addr)
		if err != nil {
			return fmt.Errorf("starting DHCP listener: %w", err)
		}
	}
	s.conn = conn

	slog.Info("DHCP server started",
		"pool", fmt.Sprintf("%s-%s", s.poolStart, s.poolEnd),
		"gateway", s.gateway,
		"lease_duration", s.leaseDur,
	)

	go s.serve()
	return nil
}

// Stop shuts down the DHCP server.
func (s *DHCPServer) Stop() error {
	close(s.stopCh)
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

func (s *DHCPServer) serve() {
	buf := make([]byte, 1500)
	for {
		select {
		case <-s.stopCh:
			return
		default:
		}

		s.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, addr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			slog.Error("DHCP read error", "error", err)
			return
		}

		data := make([]byte, n)
		copy(data, buf[:n])
		go s.handlePacket(data, addr)
	}
}

func (s *DHCPServer) handlePacket(data []byte, _ *net.UDPAddr) {
	if len(data) < 240 {
		return // Invalid DHCP packet
	}

	// Parse minimal DHCP info
	mac := net.HardwareAddr(data[28:34])
	msgType := s.parseDHCPMessageType(data)

	slog.Debug("DHCP packet received",
		"mac", mac,
		"type", msgType,
	)

	switch msgType {
	case dhcpDiscover:
		s.handleDiscover(data, mac)
	case dhcpRequest:
		s.handleRequest(data, mac)
	case dhcpRelease:
		s.handleRelease(mac)
	}
}

func (s *DHCPServer) handleDiscover(data []byte, mac net.HardwareAddr) {
	ip := s.allocateIP(mac)
	if ip == nil {
		slog.Warn("no available IP in DHCP pool", "mac", mac)
		return
	}

	xid := data[4:8]
	offer := s.buildResponse(xid, mac, ip, dhcpOffer)
	s.sendTo(offer, mac)
}

func (s *DHCPServer) handleRequest(data []byte, mac net.HardwareAddr) {
	// Get requested IP from option 50 or use ciaddr
	requestedIP := s.parseRequestedIP(data)
	if requestedIP == nil {
		requestedIP = net.IP(data[12:16]) // ciaddr
	}

	if requestedIP == nil {
		slog.Warn("DHCP request without requested IP", "mac", mac)
		return
	}

	// Check if this IP is in our pool
	if !s.isInPool(requestedIP) {
		// Send NAK
		xid := data[4:8]
		nak := s.buildResponse(xid, mac, requestedIP, dhcpNak)
		s.sendTo(nak, mac)
		return
	}

	s.mu.Lock()
	macStr := mac.String()

	// Check if IP is taken by another MAC
	if ownerMAC, isUsed := s.isIPUsedByOther(requestedIP, mac); isUsed {
		s.mu.Unlock()
		slog.Warn("IP requested but already in use",
			"ip", requestedIP,
			"mac", mac,
			"owner_mac", ownerMAC,
		)
		xid := data[4:8]
		nak := s.buildResponse(xid, mac, requestedIP, dhcpNak)
		s.sendTo(nak, mac)
		return
	}

	// Clear any provisional offer for this MAC
	delete(s.offers, macStr)

	// Release old lease for this MAC if it exists and has a different IP
	if existing, ok := s.leases[macStr]; ok {
		if !existing.IP.Equal(requestedIP) {
			delete(s.usedIPs, existing.IP.String())
		}
	}

	// Assign the confirmed lease
	lease := &Lease{
		IP:     requestedIP,
		MAC:    mac,
		Expiry: time.Now().Add(s.leaseDur),
	}
	s.leases[macStr] = lease
	s.usedIPs[requestedIP.String()] = macStr
	s.mu.Unlock()

	xid := data[4:8]
	ack := s.buildResponse(xid, mac, requestedIP, dhcpAck)
	s.sendTo(ack, mac)

	slog.Info("DHCP lease assigned",
		"ip", requestedIP,
		"mac", mac,
		"lease_duration", s.leaseDur,
	)
}

func (s *DHCPServer) handleRelease(mac net.HardwareAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()

	macStr := mac.String()

	// Remove any provisional offer
	if offeredIP, ok := s.offers[macStr]; ok {
		delete(s.usedIPs, offeredIP.String())
		delete(s.offers, macStr)
	}

	// Remove confirmed lease
	if lease, ok := s.leases[macStr]; ok {
		delete(s.usedIPs, lease.IP.String())
		delete(s.leases, macStr)
		slog.Info("DHCP lease released", "ip", lease.IP, "mac", mac)
	}
}

func (s *DHCPServer) allocateIP(mac net.HardwareAddr) net.IP {
	s.mu.Lock()
	defer s.mu.Unlock()

	macStr := mac.String()

	// Check if MAC already has a confirmed lease
	if lease, ok := s.leases[macStr]; ok {
		if time.Now().Before(lease.Expiry) {
			return lease.IP
		}
		// Lease expired, release it
		delete(s.usedIPs, lease.IP.String())
		delete(s.leases, macStr)
	}

	// Check if MAC already has a pending offer
	if offeredIP, ok := s.offers[macStr]; ok {
		return offeredIP
	}

	// Find next available IP
	ip := make(net.IP, len(s.poolStart))
	copy(ip, s.poolStart)
	for {
		if _, used := s.usedIPs[ip.String()]; !used {
			// Mark as provisionally offered
			s.offers[macStr] = ip
			s.usedIPs[ip.String()] = macStr
			return ip
		}
		nextIP := s.ipPlusOne(ip)
		if nextIP == nil || ip.Equal(s.poolEnd) {
			break
		}
		ip = nextIP
	}

	return nil
}

func (s *DHCPServer) isInPool(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if !s.subnet.Contains(ip) {
		return false
	}
	// Check if IP is within the pool range
	if compareIPs(ip, s.poolStart) < 0 || compareIPs(ip, s.poolEnd) > 0 {
		return false
	}
	return true
}

func (s *DHCPServer) isIPUsedByOther(ip net.IP, mac net.HardwareAddr) (net.HardwareAddr, bool) {
	macStr := mac.String()
	if ownerMAC, ok := s.usedIPs[ip.String()]; ok && ownerMAC != macStr {
		macAddr, err := net.ParseMAC(ownerMAC)
		if err != nil {
			return nil, true
		}
		return macAddr, true
	}
	return nil, false
}

func (s *DHCPServer) parseDHCPMessageType(data []byte) byte {
	// DHCP options start at offset 240
	if len(data) < 241 {
		return 0
	}
	pos := 240
	for pos < len(data)-1 {
		if data[pos] == 0 { // Pad
			pos++
			continue
		}
		if data[pos] == 255 { // End
			break
		}
		if pos+1 >= len(data) {
			break
		}
		optLen := int(data[pos+1])
		if data[pos] == optionDHCPMessageType && optLen == 1 && pos+2 < len(data) {
			return data[pos+2]
		}
		pos += 2 + optLen
	}
	return 0
}

func (s *DHCPServer) parseRequestedIP(data []byte) net.IP {
	if len(data) < 241 {
		return nil
	}
	pos := 240
	for pos < len(data)-1 {
		if data[pos] == 0 {
			pos++
			continue
		}
		if data[pos] == 255 {
			break
		}
		if pos+1 >= len(data) {
			break
		}
		optLen := int(data[pos+1])
		if data[pos] == 50 && optLen == 4 && pos+2+4 <= len(data) {
			return net.IP(data[pos+2 : pos+6])
		}
		pos += 2 + optLen
	}
	return nil
}

func (s *DHCPServer) buildResponse(xid []byte, mac net.HardwareAddr, ip net.IP, msgType byte) []byte {
	packet := make([]byte, 240+64) // Enough for typical options

	// BOOTP header
	packet[0] = 2                         // Boot reply
	packet[1] = 1                         // Ethernet
	packet[2] = 6                         // Hardware address length
	packet[3] = 0                         // Hops
	copy(packet[4:8], xid)               // Transaction ID
	packet[8] = 0                         // Seconds elapsed
	packet[9] = 0
	packet[10] = 0                        // Bootp flags (unicast)
	packet[11] = 0
	packet[12] = 0                        // ciaddr (client IP)
	packet[13] = 0
	packet[14] = 0
	packet[15] = 0
	copy(packet[16:20], ip)              // yiaddr (your IP)
	copy(packet[20:24], s.gateway)       // siaddr (server IP)
	copy(packet[24:28], s.gateway)       // giaddr (relay agent)
	copy(packet[28:34], mac)             // Client hardware address
	// 16 bytes of padding (zeros)
	// Server hostname (64 bytes) - zeros
	// Boot file name (128 bytes) - zeros

	// Magic cookie
	packet[236] = 99
	packet[237] = 130
	packet[238] = 83
	packet[239] = 99

	// DHCP options
	pos := 240

	// Message type
	packet[pos] = optionDHCPMessageType
	packet[pos+1] = 1
	packet[pos+2] = msgType
	pos += 3

	// Subnet mask
	packet[pos] = optionSubnetMask
	packet[pos+1] = 4
	copy(packet[pos+2:pos+6], s.subnet.Mask)
	pos += 6

	// Router (gateway)
	packet[pos] = optionRouter
	packet[pos+1] = 4
	copy(packet[pos+2:pos+6], s.gateway)
	pos += 6

	// DNS servers
	packet[pos] = optionDNSServers
	packet[pos+1] = byte(len(s.dnsAddrs) * 4)
	for _, dns := range s.dnsAddrs {
		copy(packet[pos+2:pos+6], dns.To4())
		pos += 4
	}
	// Adjust - the loop already moved pos
	// Recalculate: we wrote option + len + data
	// pos already advanced by 2 + len

	// Lease time
	leaseSecs := uint32(s.leaseDur.Seconds())
	packet[pos] = optionLeaseTime
	packet[pos+1] = 4
	packet[pos+2] = byte(leaseSecs >> 24)
	packet[pos+3] = byte(leaseSecs >> 16)
	packet[pos+4] = byte(leaseSecs >> 8)
	packet[pos+5] = byte(leaseSecs)
	pos += 6

	// Server identifier
	packet[pos] = optionServerID
	packet[pos+1] = 4
	copy(packet[pos+2:pos+6], s.gateway)
	pos += 6

	// End option
	packet[pos] = 255
	pos++

	return packet[:pos]
}

func (s *DHCPServer) sendTo(data []byte, mac net.HardwareAddr) {
	// Send directly via UDP to the client
	// In a real scenario, we'd need to handle the TUN interface for broadcast
	// For now, send via UDP to the broadcast address
	addr := &net.UDPAddr{
		IP:   net.IPv4bcast,
		Port: dhcpClientPort,
	}

	// Also try to send to the TUN interface broadcast
	s.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := s.conn.WriteTo(data, addr); err != nil {
		slog.Warn("DHCP send error (broadcast)", "mac", mac, "error", err)
	}

	// Also send directly to client if we know its IP
	// This is done by writing to the TUN interface
	if s.iface != nil {
		// Build Ethernet-like frame for the TUN interface
		// TUN interfaces work at IP level, so we send the IP packet
		// For now, the broadcast should suffice for DHCP clients on the virtual network
	}

	// Since we're using TUN (layer 3), the DHCP client will receive
	// broadcast packets routed through the virtual network
}

func (s *DHCPServer) ipPlusOne(ip net.IP) net.IP {
	next := make(net.IP, len(ip))
	copy(next, ip)
	for j := len(next) - 1; j >= 0; j-- {
		next[j]++
		if next[j] != 0 {
			break
		}
	}
	if compareIPs(next, s.poolEnd) > 0 {
		return nil
	}
	return next
}

// compareIPs compares two IPv4 addresses.
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func compareIPs(a, b net.IP) int {
	a4 := a.To4()
	b4 := b.To4()
	if a4 == nil || b4 == nil {
		return 0
	}
	for i := 0; i < 4; i++ {
		if a4[i] < b4[i] {
			return -1
		}
		if a4[i] > b4[i] {
			return 1
		}
	}
	return 0
}
