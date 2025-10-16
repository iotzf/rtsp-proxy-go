package main

import (
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"rtsp-proxy-go/rtsp_protocol"
)

// RTSPServer represents an RTSP server

type RTSPServer struct {
	Listener     net.Listener
	Port         int
	SessionMgr   *rtsp_protocol.SessionManager
	Handler      RequestHandler
	Running      bool
}

// RequestHandler is a function that handles RTSP requests

type RequestHandler func(conn *rtsp_protocol.Connection, req *rtsp_protocol.Request) *rtsp_protocol.Response

// DefaultRequestHandler is the default handler for RTSP requests
func DefaultRequestHandler(conn *rtsp_protocol.Connection, req *rtsp_protocol.Request) *rtsp_protocol.Response {
	// Extract CSeq from the request
	cseq := 0
	if cseqStr, exists := req.GetHeader(rtsp_protocol.HeaderCSeq); exists {
		if val, err := strconv.Atoi(cseqStr); err == nil {
			cseq = val
		}
	}

	// Handle different RTSP methods
	switch req.Method {
	case rtsp_protocol.MethodOPTIONS:
		return handleOPTIONS(req, cseq)
	case rtsp_protocol.MethodDESCRIBE:
		return handleDESCRIBE(req, cseq)
	case rtsp_protocol.MethodSETUP:
		return handleSETUP(req, cseq)
	case rtsp_protocol.MethodPLAY:
		return handlePLAY(req, cseq)
	case rtsp_protocol.MethodPAUSE:
		return handlePAUSE(req, cseq)
	case rtsp_protocol.MethodTEARDOWN:
		return handleTEARDOWN(req, cseq)
	default:
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusNotImplemented)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}
}

// handleOPTIONS handles OPTIONS requests
func handleOPTIONS(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
	resp.SetHeader(rtsp_protocol.HeaderPublic, "OPTIONS, DESCRIBE, SETUP, PLAY, PAUSE, TEARDOWN")
	return resp
}

// handleDESCRIBE handles DESCRIBE requests
func handleDESCRIBE(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	// Create a simple SDP response
	sdp := `v=0
`
	sdp += fmt.Sprintf("o=- %d %d IN IP4 %s\n", time.Now().Unix(), 1, "127.0.0.1")
	sdp += fmt.Sprintf("s=RTSP Proxy Stream (TCP)\n")
	sdp += fmt.Sprintf("c=IN IP4 %s\n", "127.0.0.1")
	sdp += fmt.Sprintf("t=0 0\n")
	sdp += fmt.Sprintf("m=video 0 RTP/AVP/TCP 96\n")
	sdp += fmt.Sprintf("a=rtpmap:96 H264/90000\n")
	sdp += fmt.Sprintf("a=control:streamid=0\n")

	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
	resp.SetHeader(rtsp_protocol.HeaderContentType, rtsp_protocol.ContentTypeSDP)
	resp.SetBody([]byte(sdp))
	return resp
}

// handleSETUP handles SETUP requests with enhanced RTP/AVP/TCP support
func handleSETUP(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	// Parse transport header
	transportStr, exists := req.GetHeader(rtsp_protocol.HeaderTransport)
	if !exists {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusBadRequest)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	transport, err := rtsp_protocol.ParseTransport(transportStr)
	if err != nil {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusBadRequest)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	// Create a new session
	session, err := rtsp_protocol.NewSession()
	if err != nil {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusInternalServerError)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	// Add transport to session
	session.AddTransport(transport)
	session.SetState(rtsp_protocol.SessionStateReady)

	// Create response
	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
	resp.SetSession(session.ID, 60)

	// Set transport in response
	responseTransport := rtsp_protocol.NewTransport(transport.Protocol)
	
	// 对于RTP/AVP/TCP，重点处理interleaved通道
	if strings.Contains(string(transport.Protocol), "TCP") {
		// 确保interleaved通道已设置
		if transport.Interleaved == nil {
			// 如果客户端没有指定interleaved通道，默认设置RTP:0, RTCP:1
			responseTransport.Interleaved = &rtsp_protocol.InterleavedPair{
				RTP:  0,
				RTCP: 1,
			}
		} else {
			// 使用客户端请求的interleaved通道
			responseTransport.Interleaved = transport.Interleaved
		}
	} else if transport.ClientPort != nil {
		// 对于UDP模式，处理端口信息
		responseTransport.ClientPort = transport.ClientPort
		// Assign server ports (just use client ports + 2 for demo purposes)
		responseTransport.ServerPort = &rtsp_protocol.PortPair{
			RTP:  transport.ClientPort.RTP + 2,
			RTCP: transport.ClientPort.RTCP + 2,
		}
	}
	
	if len(transport.Mode) > 0 {
		responseTransport.Mode = transport.Mode
	}

	resp.SetHeader(rtsp_protocol.HeaderTransport, responseTransport.String())

	return resp
}

// handlePLAY handles PLAY requests
func handlePLAY(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	// Get session ID from request
	sessionID := ""
	if sessionStr, exists := req.GetHeader(rtsp_protocol.HeaderSession); exists {
		// Session ID might be followed by ;timeout=XX
		if idx := strings.Index(sessionStr, ";"); idx != -1 {
			sessionID = sessionStr[:idx]
		} else {
			sessionID = sessionStr
		}
	} else {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusSessionNotFound)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	// For demo purposes, we'll just create a response without actually checking the session
	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
	resp.SetSession(sessionID)

	// Set RTP-Info header (example)
	resp.SetHeader("RTP-Info", "url=rtsp://localhost:8555/stream;seq=0;rtptime=0")

	return resp
}

// handlePAUSE handles PAUSE requests
func handlePAUSE(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	// Get session ID from request
	sessionID := ""
	if sessionStr, exists := req.GetHeader(rtsp_protocol.HeaderSession); exists {
		// Session ID might be followed by ;timeout=XX
		if idx := strings.Index(sessionStr, ";"); idx != -1 {
			sessionID = sessionStr[:idx]
		} else {
			sessionID = sessionStr
		}
	} else {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusSessionNotFound)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
	resp.SetSession(sessionID)

	return resp
}

// handleTEARDOWN handles TEARDOWN requests
func handleTEARDOWN(req *rtsp_protocol.Request, cseq int) *rtsp_protocol.Response {
	// Check if session ID exists in request
	if _, exists := req.GetHeader(rtsp_protocol.HeaderSession); !exists {
		resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusSessionNotFound)
		resp.SetCSeq(cseq)
		resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
		return resp
	}

	resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusOK)
	resp.SetCSeq(cseq)
	resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")

	return resp
}

// NewRTSPServer creates a new RTSP server
func NewRTSPServer(port int, handler RequestHandler) *RTSPServer {
	if handler == nil {
		handler = DefaultRequestHandler
	}

	return &RTSPServer{
		Port:       port,
		SessionMgr: rtsp_protocol.NewSessionManager(),
		Handler:    handler,
		Running:    false,
	}
}

// Start starts the RTSP server
func (s *RTSPServer) Start() error {
	addr := fmt.Sprintf(":%d", s.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	s.Listener = listener
	s.Running = true

	// Start session cleanup worker
	s.SessionMgr.StartCleanupWorker(30 * time.Second)

	log.Printf("RTSP TCP server started on port %d", s.Port)

	// Accept and handle connections
	go func() {
		for s.Running {
			conn, err := s.Listener.Accept()
			if err != nil {
				if !s.Running {
					break
				}
				log.Printf("Failed to accept connection: %v", err)
				continue
			}

			// Handle the connection in a new goroutine
			go s.handleConnection(conn)
		}
	}()

	return nil
}

// Stop stops the RTSP server
func (s *RTSPServer) Stop() error {
	s.Running = false
	if s.Listener != nil {
		return s.Listener.Close()
	}
	return nil
}

// handleConnection handles a single client connection with enhanced interleaved data support
func (s *RTSPServer) handleConnection(conn net.Conn) {
	defer conn.Close()

	log.Printf("New TCP client connected: %s", conn.RemoteAddr())

	// Create an RTSP connection
	rtspConn := rtsp_protocol.NewConnection(conn)

	// Set enhanced interleaved data handler for RTP/AVP/TCP
	rtspConn.SetInterleavedHandler(func(channelID byte, data []byte) {
		// 根据通道ID区分RTP和RTCP数据
		dataType := "RTP"
		if channelID%2 == 1 { // 奇数通道通常用于RTCP
			dataType = "RTCP"
		}
		log.Printf("Received %s interleaved data on channel %d, length: %d", dataType, channelID, len(data))
		
		// 在实际应用中，这里可以处理收到的媒体数据
		// 例如进行转发、解码或分析
	})

	// Handle messages from the client
	for s.Running {
		// Receive a message
		data, err := rtspConn.ReceiveMessage()
		if err != nil {
			log.Printf("Error receiving message: %v", err)
			break
		}

		// Check if it's interleaved data (starts with $)
		if len(data) > 0 && data[0] == 0x24 {
			// Already handled by the interleaved handler
			continue
		}

		// Parse the request
		req, err := rtsp_protocol.ParseRequest(data)
		if err != nil {
			log.Printf("Error parsing request: %v", err)
			// Send a 400 Bad Request response
			resp := rtsp_protocol.NewResponse(rtsp_protocol.StatusBadRequest)
			resp.SetHeader(rtsp_protocol.HeaderServer, "RTSP-Proxy-Go/1.0")
			rtspConn.SendResponse(resp)
			continue
		}

		log.Printf("Received %s request for %s", req.Method, req.URL)

		// Handle the request
		resp := s.Handler(rtspConn, req)

		// Send the response
		if err := rtspConn.SendResponse(resp); err != nil {
			log.Printf("Error sending response: %v", err)
			break
		}
	}

	log.Printf("TCP client disconnected: %s", conn.RemoteAddr())
}

func main() {
	// Create and start the RTSP TCP server on port 8555
	server := NewRTSPServer(8555, nil)
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start RTSP TCP server: %v", err)
	}

	// Keep the main goroutine running
	select {}
}