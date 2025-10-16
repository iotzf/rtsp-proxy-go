package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"rtsp-proxy-go/rtsp_protocol"
)

// RTSPClient represents an RTSP client

type RTSPClient struct {
	Conn       *rtsp_protocol.Connection
	URL        string
	SessionID  string
	CSeq       int
	ServerURL  string
	ServerPort int
}

// NewRTSPClient creates a new RTSP client

func NewRTSPClient(serverURL string, serverPort int) *RTSPClient {
	return &RTSPClient{
		ServerURL:  serverURL,
		ServerPort: serverPort,
		CSeq:       1,
	}
}

// Connect establishes a connection to the RTSP server

func (c *RTSPClient) Connect() error {
	addr := fmt.Sprintf("%s:%d", c.ServerURL, c.ServerPort)
	conn, err := rtsp_protocol.Dial(addr)
	if err != nil {
		return fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	c.Conn = conn
	log.Printf("Connected to RTSP server at %s", addr)

	// Set interleaved data handler for RTP/AVP/TCP
	c.Conn.SetInterleavedHandler(func(channelID byte, data []byte) {
		log.Printf("Received interleaved data on channel %d, length: %d", channelID, len(data))
		// 在实际应用中，这里可以处理收到的RTP/RTCP数据包
		// For RTP/AVP/TCP, channel 0 is typically RTP, channel 1 is RTCP
		if channelID == 0 {
			log.Println("This is RTP data")
		} else if channelID == 1 {
			log.Println("This is RTCP data")
		}
	})

	return nil
}

// Disconnect closes the connection to the RTSP server

func (c *RTSPClient) Disconnect() error {
	if c.Conn != nil {
		return c.Conn.Close()
	}
	return nil
}

// SendRequest sends an RTSP request and returns the response

func (c *RTSPClient) SendRequest(req *rtsp_protocol.Request) (*rtsp_protocol.Response, error) {
	// Set CSeq
	req.SetCSeq(c.CSeq)
	c.CSeq++

	// Set Session header if we have a session ID
	if c.SessionID != "" {
		req.SetSession(c.SessionID)
	}

	// Send the request
	if err := c.Conn.SendRequest(req); err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Receive the response
	for {
		data, err := c.Conn.ReceiveMessage()
		if err != nil {
			return nil, fmt.Errorf("failed to receive response: %w", err)
		}

		// Check if it's interleaved data
		if len(data) > 0 && data[0] == 0x24 {
			// Already handled by the interleaved handler
			continue
		}

		// Parse the response
		resp, err := rtsp_protocol.ParseResponse(data)
		if err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		// Update session ID if present
		if sessionStr, exists := resp.GetHeader(rtsp_protocol.HeaderSession); exists {
			// Session ID might be followed by ;timeout=XX
			if idx := strings.Index(sessionStr, ";"); idx != -1 {
				c.SessionID = sessionStr[:idx]
			} else {
				c.SessionID = sessionStr
			}
		}

		return resp, nil
	}
}

// OPTIONS sends an OPTIONS request

func (c *RTSPClient) OPTIONS(url string) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodOPTIONS, url)
	return c.SendRequest(req)
}

// DESCRIBE sends a DESCRIBE request

func (c *RTSPClient) DESCRIBE(url string) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodDESCRIBE, url)
	req.SetHeader(rtsp_protocol.HeaderAccept, rtsp_protocol.ContentTypeSDP)
	return c.SendRequest(req)
}

// SETUP sends a SETUP request with RTP/AVP/TCP transport

func (c *RTSPClient) SETUP(url string, transport *rtsp_protocol.Transport) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodSETUP, url)
	req.SetHeader(rtsp_protocol.HeaderTransport, transport.String())
	return c.SendRequest(req)
}

// PLAY sends a PLAY request

func (c *RTSPClient) PLAY(url string) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodPLAY, url)
	return c.SendRequest(req)
}

// PAUSE sends a PAUSE request

func (c *RTSPClient) PAUSE(url string) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodPAUSE, url)
	return c.SendRequest(req)
}

// TEARDOWN sends a TEARDOWN request

func (c *RTSPClient) TEARDOWN(url string) (*rtsp_protocol.Response, error) {
	req := rtsp_protocol.NewRequest(rtsp_protocol.MethodTEARDOWN, url)
	return c.SendRequest(req)
}

// SendInterleavedDataDemo demonstrates sending interleaved data (for testing)

func (c *RTSPClient) SendInterleavedDataDemo(channelID byte, data []byte) error {
	return c.Conn.SendInterleavedData(channelID, data)
}

func main() {
	// Create a new RTSP client
	client := NewRTSPClient("localhost", 8554)

	// Connect to the server
	if err := client.Connect(); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer client.Disconnect()

	// Test OPTIONS
	log.Println("Sending OPTIONS request...")
	resp, err := client.OPTIONS("rtsp://localhost:8554/stream")
	if err != nil {
		log.Fatalf("OPTIONS failed: %v", err)
	}
	log.Printf("OPTIONS response: %d %s", resp.Status, resp.Reason)
	if public, exists := resp.GetHeader(rtsp_protocol.HeaderPublic); exists {
		log.Printf("Supported methods: %s", public)
	}

	// Test DESCRIBE
	log.Println("\nSending DESCRIBE request...")
	resp, err = client.DESCRIBE("rtsp://localhost:8554/stream")
	if err != nil {
		log.Fatalf("DESCRIBE failed: %v", err)
	}
	log.Printf("DESCRIBE response: %d %s", resp.Status, resp.Reason)
	if contentType, exists := resp.GetHeader(rtsp_protocol.HeaderContentType); exists {
		log.Printf("Content-Type: %s", contentType)
	}
	log.Printf("SDP content:\n%s", string(resp.Body))

	// Test SETUP with RTP/AVP/TCP - 这是与普通UDP客户端的主要区别
	log.Println("\nSending SETUP request with RTP/AVP/TCP...")
	// 使用RTP/AVP/TCP协议而不是RTP/AVP
	transport := rtsp_protocol.NewTransport(rtsp_protocol.TransportRTP_AVP_TCP)
	// 对于RTP/AVP/TCP，我们使用interleaved通道而不是UDP端口
	transport.Interleaved = &rtsp_protocol.InterleavedPair{RTP: 0, RTCP: 1}
	transport.Mode = []rtsp_protocol.TransportMode{rtsp_protocol.TransportModePlay}

	resp, err = client.SETUP("rtsp://localhost:8554/stream/streamid=0", transport)
	if err != nil {
		log.Fatalf("SETUP failed: %v", err)
	}
	log.Printf("SETUP response: %d %s", resp.Status, resp.Reason)
	if session, exists := resp.GetHeader(rtsp_protocol.HeaderSession); exists {
		log.Printf("Session: %s", session)
	}
	if transportResp, exists := resp.GetHeader(rtsp_protocol.HeaderTransport); exists {
		log.Printf("Transport response: %s", transportResp)
		log.Println("Using RTP/AVP/TCP with interleaved channels for RTP data")
	}

	// Test PLAY
	log.Println("\nSending PLAY request...")
	resp, err = client.PLAY("rtsp://localhost:8554/stream")
	if err != nil {
		log.Fatalf("PLAY failed: %v", err)
	}
	log.Printf("PLAY response: %d %s", resp.Status, resp.Reason)
	if rtpInfo, exists := resp.GetHeader("RTP-Info"); exists {
		log.Printf("RTP-Info: %s", rtpInfo)
	}

	// Play for a few seconds - 注意：在实际应用中，这里会收到交错的RTP数据
	log.Println("\nPlaying for 5 seconds (listening for interleaved RTP/RTCP data)...")
	time.Sleep(5 * time.Second)

	// Test PAUSE
	log.Println("\nSending PAUSE request...")
	resp, err = client.PAUSE("rtsp://localhost:8554/stream")
	if err != nil {
		log.Fatalf("PAUSE failed: %v", err)
	}
	log.Printf("PAUSE response: %d %s", resp.Status, resp.Reason)

	// Test TEARDOWN
	log.Println("\nSending TEARDOWN request...")
	resp, err = client.TEARDOWN("rtsp://localhost:8554/stream")
	if err != nil {
		log.Fatalf("TEARDOWN failed: %v", err)
	}
	log.Printf("TEARDOWN response: %d %s", resp.Status, resp.Reason)

	log.Println("\nRTSP client test with RTP/AVP/TCP completed successfully")
}
