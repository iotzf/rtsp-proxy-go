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

// RTSPProxy represents an RTSP proxy server supporting RTP/AVP/TCP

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
	ClientConn        *rtsp_protocol.Connection
	UpstreamConn      *rtsp_protocol.Connection
	ClientSessionID   string
	UpstreamSessionID string
	Lock              sync.RWMutex
	Closed            bool
	// For RTP/AVP/TCP, we don't need UDP ports, just track interleaved channels
	InterleavedChannels map[int]bool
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

	log.Printf("RTSP RTP/AVP/TCP proxy server started on port %d, upstream server: %s:%d", 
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
		ClientConn:        clientRTSPConn,
		UpstreamConn:      upstreamRTSPConn,
		ClientSessionID:   "",
		UpstreamSessionID: "",
		Closed:            false,
		InterleavedChannels: make(map[int]bool),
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

		// Check if it's interleaved data (RTP/AVP/TCP)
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
			// Handle SETUP request specially to manage interleaved channels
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
		session.Lock.Unlock()
	}()

	for !session.Closed {
		// Receive message from upstream server
		data, err := session.UpstreamConn.ReceiveMessage()
		if err != nil {
			log.Printf("Error receiving message from upstream: %v", err)
			break
		}

		// Check if it's interleaved data (RTP/AVP/TCP)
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
			if sessionID, exists := resp.GetHeader(rtsp_protocol.HeaderSession); exists {
				// Store upstream session ID
				session.UpstreamSessionID = strings.Fields(sessionID)[0]

				// Generate a new session ID for the client
				newSessionID := fmt.Sprintf("%d-%d", time.Now().Unix(), time.Now().UnixNano()%1000000)
				session.ClientSessionID = newSessionID

				// Replace session ID in response
				resp.SetHeader(rtsp_protocol.HeaderSession, newSessionID+":timeout=60")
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

// handleSetupRequest handles SETUP requests to establish RTP/AVP/TCP forwarding

func (p *RTSPProxy) handleSetupRequest(req *rtsp_protocol.Request, session *ProxySession) {
	// Parse transport header from client
	if transportStr, exists := req.GetHeader(rtsp_protocol.HeaderTransport); exists {
		transport, err := rtsp_protocol.ParseTransport(transportStr)
		if err == nil && (transport.Protocol == rtsp_protocol.TransportRTP_AVP_TCP || transport.Protocol == rtsp_protocol.TransportRTP_AVP) {
			session.Lock.Lock()
			defer session.Lock.Unlock()

			// For RTP/AVP/TCP, use interleaved channels
			if transport.Protocol == rtsp_protocol.TransportRTP_AVP_TCP {
				// Store interleaved channels
				if transport.Interleaved != nil {
					session.InterleavedChannels[transport.Interleaved.RTP] = true
					if transport.Interleaved.RTCP > 0 {
						session.InterleavedChannels[transport.Interleaved.RTCP] = true
					}
					log.Printf("Using interleaved channels: RTP=%d, RTCP=%d", 
						transport.Interleaved.RTP, transport.Interleaved.RTCP)
				}
			} else if transport.Protocol == rtsp_protocol.TransportRTP_AVP {
				// If client requests UDP but we want to use TCP, convert to RTP/AVP/TCP
				log.Printf("Converting RTP/AVP to RTP/AVP/TCP")
				proxyTransport := rtsp_protocol.NewTransport(rtsp_protocol.TransportRTP_AVP_TCP)
				// For RTP/AVP/TCP, use the same transport but ensure it's TCP
				proxyTransport.Protocol = rtsp_protocol.TransportRTP_AVP_TCP
				proxyTransport.Mode = transport.Mode
				req.SetHeader(rtsp_protocol.HeaderTransport, proxyTransport.String())
				
				// Store interleaved channels
				session.InterleavedChannels[0] = true
				session.InterleavedChannels[1] = true
			}
		}
	}
}

// modifyTransportHeader modifies the transport header in responses for RTP/AVP/TCP

func (p *RTSPProxy) modifyTransportHeader(transportStr string, resp *rtsp_protocol.Response, session *ProxySession) {
	transport, err := rtsp_protocol.ParseTransport(transportStr)
	if err != nil {
		log.Printf("Error parsing transport header: %v", err)
		return
	}

	// Always use RTP/AVP/TCP for client
	proxyTransport := rtsp_protocol.NewTransport(rtsp_protocol.TransportRTP_AVP_TCP)
	
	// For RTP/AVP/TCP, ensure protocol is set correctly
		proxyTransport.Protocol = rtsp_protocol.TransportRTP_AVP_TCP
	proxyTransport.Mode = transport.Mode
	
	// Update response with RTP/AVP/TCP transport
	resp.SetHeader(rtsp_protocol.HeaderTransport, proxyTransport.String())
	log.Printf("Modified transport header to RTP/AVP/TCP with interleaved channels 0-1")
}

func main() {
	// Default upstream server is localhost:8555 (our RTP/AVP/TCP server port)
	upstreamServer := "127.0.0.1"
	upstreamPort := 8555
	proxyPort := 8557

	// Create and start the RTSP proxy
	proxy := NewRTSPProxy(proxyPort, upstreamServer, upstreamPort)
	if err := proxy.Start(); err != nil {
		log.Fatalf("Failed to start RTSP RTP/AVP/TCP proxy: %v", err)
	}

	log.Printf("RTSP RTP/AVP/TCP proxy running on port %d, forwarding to %s:%d", 
		proxyPort, upstreamServer, upstreamPort)

	// Keep the main goroutine running
	select {}
}