package main

import (
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"rtsp-proxy-go/rtsp_protocol"
)

// RTSPProxy represents an RTSP proxy server
type RTSPProxy struct {
	Listener       net.Listener
	Port           int
	UpstreamServer string
	UpstreamPort   int
	SessionMgr     *ProxySessionManager
	Running        bool
}

// ProxySession represents a session between a client and upstream server
type ProxySession struct {
	ClientConn       *rtsp_protocol.Connection
	UpstreamConn     *rtsp_protocol.Connection
	ClientSessionID  string
	UpstreamSessionID string
	Lock             sync.RWMutex
	ClientUDP        *UDPPortPair
	UpstreamUDP      *UDPPortPair
	Closed           bool
}

// UDPPortPair represents a pair of UDP ports for RTP and RTCP
type UDPPortPair struct {
	RTPConn   *net.UDPConn
	RTCPConn  *net.UDPConn
	RTPAddr   *net.UDPAddr
	RTCPAddr  *net.UDPAddr
	LocalAddr *net.UDPAddr
}

// ProxySessionManager manages proxy sessions
type ProxySessionManager struct {
	sessions map[string]*ProxySession
	lock     sync.RWMutex
}

// NewProxySessionManager creates a new proxy session manager
func NewProxySessionManager() *ProxySessionManager {
	return &ProxySessionManager{
		sessions: make(map[string]*ProxySession),
	}
}

// AddSession adds a new session
func (sm *ProxySessionManager) AddSession(key string, session *ProxySession) {
	sm.lock.Lock()
	defer sm.lock.Unlock()
	sm.sessions[key] = session
}

// GetSession gets a session by key
func (sm *ProxySessionManager) GetSession(key string) (*ProxySession, bool) {
	sm.lock.RLock()
	defer sm.lock.RUnlock()
	session, exists := sm.sessions[key]
	return session, exists
}

// RemoveSession removes a session
func (sm *ProxySessionManager) RemoveSession(key string) {
	sm.lock.Lock()
	defer sm.lock.Unlock()
	delete(sm.sessions, key)
}

// NewRTSPProxy creates a new RTSP proxy server
func NewRTSPProxy(port int, upstreamServer string, upstreamPort int) *RTSPProxy {
	return &RTSPProxy{
		Port:           port,
		UpstreamServer: upstreamServer,
		UpstreamPort:   upstreamPort,
		SessionMgr:     NewProxySessionManager(),
		Running:        false,
	}
}

// Start starts the RTSP proxy server
func (p *RTSPProxy) Start() error {
	addr := fmt.Sprintf(":%d", p.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	p.Listener = listener
	p.Running = true

	log.Printf("RTSP proxy server started on port %d, upstream server: %s:%d", 
		p.Port, p.UpstreamServer, p.UpstreamPort)

	// Accept and handle connections
	go func() {
		for p.Running {
			conn, err := p.Listener.Accept()
			if err != nil {
				if !p.Running {
					break
				}
				log.Printf("Failed to accept connection: %v", err)
				continue
			}

			// Handle the connection in a new goroutine
			go p.handleClientConnection(conn)
		}
	}()

	return nil
}

// Stop stops the RTSP proxy server
func (p *RTSPProxy) Stop() error {
	p.Running = false
	if p.Listener != nil {
		return p.Listener.Close()
	}
	return nil
}

// handleClientConnection handles a client connection and creates a corresponding upstream connection
func (p *RTSPProxy) handleClientConnection(clientConn net.Conn) {
	defer clientConn.Close()

	// Create RTSP connection for client
	clientRTSPConn := rtsp_protocol.NewConnection(clientConn)
	
	// Connect to upstream server
	upstreamConn, err := net.Dial("tcp", fmt.Sprintf("%s:%d", p.UpstreamServer, p.UpstreamPort))
	if err != nil {
		log.Printf("Failed to connect to upstream server: %v", err)
		return
	}
	defer upstreamConn.Close()

	// Create RTSP connection for upstream
	upstreamRTSPConn := rtsp_protocol.NewConnection(upstreamConn)

	// Create a new proxy session
	session := &ProxySession{
		ClientConn:       clientRTSPConn,
		UpstreamConn:     upstreamRTSPConn,
		ClientSessionID:  "",
		UpstreamSessionID: "",
		ClientUDP:        nil,
		UpstreamUDP:      nil,
		Closed:           false,
	}

	// Add session to manager using client address as key (temporary until proper session ID is established)
	p.SessionMgr.AddSession(clientConn.RemoteAddr().String(), session)
	defer p.SessionMgr.RemoveSession(clientConn.RemoteAddr().String())

	log.Printf("New client connected: %s", clientConn.RemoteAddr())

	// Start client to upstream forwarding
	go p.forwardClientToUpstream(session)
	// Start upstream to client forwarding
	go p.forwardUpstreamToClient(session)

	// Wait for session to close
	for !session.Closed {
		time.Sleep(100 * time.Millisecond)
	}

	log.Printf("Client disconnected: %s", clientConn.RemoteAddr())
}

// forwardClientToUpstream forwards RTSP messages from client to upstream server
func (p *RTSPProxy) forwardClientToUpstream(session *ProxySession) {
	defer func() {
		session.Lock.Lock()
		session.Closed = true
		session.Lock.Unlock()
	}()

	for !session.Closed {
		// Receive message from client
		data, err := session.ClientConn.ReceiveMessage()
		if err != nil {
			log.Printf("Error receiving message from client: %v", err)
			break
		}

		// Check if it's interleaved data
		if len(data) > 0 && data[0] == 0x24 {
			// Forward interleaved data directly
			session.UpstreamConn.Mutex.Lock()
			if _, err := session.UpstreamConn.Writer.Write(data); err != nil {
				session.UpstreamConn.Mutex.Unlock()
				log.Printf("Error forwarding interleaved data to upstream: %v", err)
				break
			}
			if err := session.UpstreamConn.Writer.Flush(); err != nil {
				session.UpstreamConn.Mutex.Unlock()
				log.Printf("Error flushing writer: %v", err)
				break
			}
			session.UpstreamConn.Mutex.Unlock()
			continue
		}

		// Parse RTSP request
		req, err := rtsp_protocol.ParseRequest(data)
		if err != nil {
			log.Printf("Error parsing request: %v", err)
			break
		}

		log.Printf("Forwarding %s request from client", req.Method)

		// Handle special cases for certain methods
		switch req.Method {
		case rtsp_protocol.MethodSETUP:
			// Handle SETUP request specially to manage UDP ports
			p.handleSetupRequest(req, session)
		case rtsp_protocol.MethodPLAY, rtsp_protocol.MethodPAUSE, rtsp_protocol.MethodTEARDOWN:
			// Update session ID in request if needed
			if session.ClientSessionID != "" {
				if _, exists := req.GetHeader(rtsp_protocol.HeaderSession); exists {
					// Replace client session ID with upstream session ID
					req.SetHeader(rtsp_protocol.HeaderSession, session.UpstreamSessionID)
				}
			}
		}

		// Send modified request to upstream server
		if err := session.UpstreamConn.SendRequest(req); err != nil {
			log.Printf("Error sending request to upstream: %v", err)
			break
		}
	}
}

// forwardUpstreamToClient forwards RTSP messages from upstream server to client
func (p *RTSPProxy) forwardUpstreamToClient(session *ProxySession) {
	defer func() {
		session.Lock.Lock()
		session.Closed = true
		// Clean up UDP connections
		if session.ClientUDP != nil {
			session.ClientUDP.RTPConn.Close()
			session.ClientUDP.RTCPConn.Close()
		}
		if session.UpstreamUDP != nil {
			session.UpstreamUDP.RTPConn.Close()
			session.UpstreamUDP.RTCPConn.Close()
		}
		session.Lock.Unlock()
	}()

	for !session.Closed {
		// Receive message from upstream server
		data, err := session.UpstreamConn.ReceiveMessage()
		if err != nil {
			log.Printf("Error receiving message from upstream: %v", err)
			break
		}

		// Check if it's interleaved data
		if len(data) > 0 && data[0] == 0x24 {
			// Forward interleaved data directly
			session.ClientConn.Mutex.Lock()
			if _, err := session.ClientConn.Writer.Write(data); err != nil {
				session.ClientConn.Mutex.Unlock()
				log.Printf("Error forwarding interleaved data to client: %v", err)
				break
			}
			if err := session.ClientConn.Writer.Flush(); err != nil {
				session.ClientConn.Mutex.Unlock()
				log.Printf("Error flushing writer: %v", err)
				break
			}
			session.ClientConn.Mutex.Unlock()
			continue
		}

		// Parse RTSP response
		resp, err := rtsp_protocol.ParseResponse(data)
		if err != nil {
			log.Printf("Error parsing response: %v", err)
			break
		}

		log.Printf("Forwarding response to client")

		// Handle special cases for certain responses
		if resp.Status == rtsp_protocol.StatusOK {
			// Handle session ID mapping for SETUP response
			if sessionIDHeader, exists := resp.GetHeader(rtsp_protocol.HeaderSession); exists {
				// Store upstream session ID
				session.UpstreamSessionID = sessionIDHeader
				if strings.Contains(sessionIDHeader, ";") {
					parts := strings.Split(sessionIDHeader, ";")
					session.UpstreamSessionID = parts[0]
				}

				// Generate a new session ID for the client
				newSessionID := fmt.Sprintf("%d-%d", time.Now().Unix(), time.Now().UnixNano()%1000000)
				session.ClientSessionID = newSessionID

				// Replace session ID in response
				resp.SetHeader(rtsp_protocol.HeaderSession, newSessionID+";timeout=60")
			}

			// Modify transport header for SETUP response
			if transport, exists := resp.GetHeader(rtsp_protocol.HeaderTransport); exists {
				p.modifyTransportHeader(transport, resp, session)
			}
		}

		// Send modified response to client
		if err := session.ClientConn.SendResponse(resp); err != nil {
			log.Printf("Error sending response to client: %v", err)
			break
		}
	}
}

// handleSetupRequest handles SETUP requests to establish UDP forwarding
func (p *RTSPProxy) handleSetupRequest(req *rtsp_protocol.Request, session *ProxySession) {
	// Parse transport header from client
	if transportStr, exists := req.GetHeader(rtsp_protocol.HeaderTransport); exists {
		transport, err := rtsp_protocol.ParseTransport(transportStr)
		if err == nil && transport.Protocol == rtsp_protocol.TransportRTP_AVP && transport.ClientPort != nil {
			// Only handle RTP/AVP (UDP) transport
			session.Lock.Lock()
			defer session.Lock.Unlock()

			// Create UDP ports for client forwarding
			clientUDP, err := createUDPPorts(transport.ClientPort.RTP, transport.ClientPort.RTCP)
			if err != nil {
				log.Printf("Error creating UDP ports for client: %v", err)
				return
			}
			session.ClientUDP = clientUDP

			// Create UDP ports for upstream forwarding
			upstreamUDP, err := createUDPPorts(0, 0) // Let OS assign ports
			if err != nil {
				log.Printf("Error creating UDP ports for upstream: %v", err)
				return
			}
			session.UpstreamUDP = upstreamUDP

			// Update transport header with proxy's upstream ports
			proxyTransport := rtsp_protocol.NewTransport(transport.Protocol)
			proxyTransport.ClientPort = &rtsp_protocol.PortPair{
				RTP:  upstreamUDP.LocalAddr.Port,
				RTCP: upstreamUDP.LocalAddr.Port + 1,
			}
			proxyTransport.Mode = transport.Mode
			req.SetHeader(rtsp_protocol.HeaderTransport, proxyTransport.String())

			// Start UDP forwarding goroutines
			go p.forwardUDP(clientUDP.RTPConn, upstreamUDP.RTPConn, "Client->Upstream RTP")
			go p.forwardUDP(clientUDP.RTCPConn, upstreamUDP.RTCPConn, "Client->Upstream RTCP")
			go p.forwardUDP(upstreamUDP.RTPConn, clientUDP.RTPConn, "Upstream->Client RTP")
			go p.forwardUDP(upstreamUDP.RTCPConn, clientUDP.RTCPConn, "Upstream->Client RTCP")
		}
	}
}

// modifyTransportHeader modifies the transport header in responses
func (p *RTSPProxy) modifyTransportHeader(transportStr string, resp *rtsp_protocol.Response, session *ProxySession) {
	transport, err := rtsp_protocol.ParseTransport(transportStr)
	if err != nil {
		log.Printf("Error parsing transport header: %v", err)
		return
	}

	// For RTP/AVP, replace server ports with proxy's client-facing ports
	if transport.Protocol == rtsp_protocol.TransportRTP_AVP && session.ClientUDP != nil {
		proxyTransport := rtsp_protocol.NewTransport(transport.Protocol)
		proxyTransport.ClientPort = &rtsp_protocol.PortPair{
			RTP:  session.ClientUDP.LocalAddr.Port,
			RTCP: session.ClientUDP.LocalAddr.Port + 1,
		}
		proxyTransport.ServerPort = &rtsp_protocol.PortPair{
			RTP:  session.ClientUDP.LocalAddr.Port,
			RTCP: session.ClientUDP.LocalAddr.Port + 1,
		}
		proxyTransport.Mode = transport.Mode
		resp.SetHeader(rtsp_protocol.HeaderTransport, proxyTransport.String())
	}
}

// createUDPPorts creates a pair of UDP ports for RTP and RTCP
func createUDPPorts(rtpPort, rtcpPort int) (*UDPPortPair, error) {
	// Create RTP UDP connection
	var rtpConn *net.UDPConn
	var err error

	if rtpPort > 0 {
		// Bind to specific port
		addr := net.UDPAddr{Port: rtpPort, IP: net.ParseIP("0.0.0.0")}
		rtpConn, err = net.ListenUDP("udp", &addr)
	} else {
		// Let OS assign port
		addr := net.UDPAddr{Port: 0, IP: net.ParseIP("0.0.0.0")}
		rtpConn, err = net.ListenUDP("udp", &addr)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create RTP UDP socket: %w", err)
	}

	// Create RTCP UDP connection (should be RTP port + 1)
	localAddr := rtpConn.LocalAddr().(*net.UDPAddr)
	rtcpPort = localAddr.Port + 1
	addr := net.UDPAddr{Port: rtcpPort, IP: net.ParseIP("0.0.0.0")}
	rtcpConn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		rtpConn.Close()
		return nil, fmt.Errorf("failed to create RTCP UDP socket: %w", err)
	}

	return &UDPPortPair{
		RTPConn:   rtpConn,
		RTCPConn:  rtcpConn,
		RTPAddr:   nil, // Will be set when we receive data
		RTCPAddr:  nil, // Will be set when we receive data
		LocalAddr: localAddr,
	}, nil
}

// forwardUDP forwards UDP packets between two connections
func (p *RTSPProxy) forwardUDP(srcConn, dstConn *net.UDPConn, direction string) {
	buffer := make([]byte, 1500) // Common MTU size

	for {
		n, addr, err := srcConn.ReadFromUDP(buffer)
		if err != nil {
			log.Printf("Error reading from UDP %s: %v", direction, err)
			break
		}

		// Send packet to destination
		_, err = dstConn.WriteToUDP(buffer[:n], addr)
		if err != nil {
			log.Printf("Error writing to UDP %s: %v", direction, err)
			break
		}
	}
}

func main() {
	// Default upstream server is localhost:8554 (standard RTSP port)
	upstreamServer := "127.0.0.1"
	upstreamPort := 8554
	proxyPort := 8556

	// Create and start the RTSP proxy
	proxy := NewRTSPProxy(proxyPort, upstreamServer, upstreamPort)
	if err := proxy.Start(); err != nil {
		log.Fatalf("Failed to start RTSP proxy: %v", err)
	}

	log.Printf("RTSP RTP/AVP proxy running on port %d, forwarding to %s:%d", 
		proxyPort, upstreamServer, upstreamPort)

	// Keep the main goroutine running
	select {}
}