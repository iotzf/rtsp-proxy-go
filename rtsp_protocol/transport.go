package rtsp_protocol

import (
	"fmt"
	"strconv"
	"strings"
)

// TransportProtocol represents the transport protocol used (RTP/AVP, RTP/AVP/TCP, etc.)
type TransportProtocol string

const (
	TransportRTP_AVP      TransportProtocol = "RTP/AVP"      // 表示Real-time Transport Protocol/Audio-Visual Profile。这是标准的RTP传输协议，通常通过UDP协议传输音视频数据，提供实时性但不保证可靠性。
	TransportRTP_AVP_TCP  TransportProtocol = "RTP/AVP/TCP"  // 值为"RTP/AVP/TCP"，表示在TCP协议上运行的RTP/AVP。这种方式适用于某些网络环境（如NAT或防火墙后面），其中UDP可能不可用或受限，通过TCP提供了更好的可靠性。
	TransportRTP_SAVP     TransportProtocol = "RTP/SAVP"     // 值为"RTP/SAVP"，表示Secure RTP/Audio-Visual Profile。这是RTP的安全版本，提供加密和认证功能，用于需要安全传输的场景。
	TransportRTP_SAVP_TCP TransportProtocol = "RTP/SAVP/TCP" // 值为"RTP/SAVP/TCP"，表示在TCP协议上运行的RTP/SAVP。这种方式适用于需要可靠传输的场景，通过TCP提供了更好的可靠性。
)

// TransportMode represents the mode of transport (play, record)
type TransportMode string

const (
	TransportModePlay   TransportMode = "play"
	TransportModeRecord TransportMode = "record"
)

// Transport represents the Transport header in RTSP
type Transport struct {
	Protocol    TransportProtocol
	ClientPort  *PortPair
	ServerPort  *PortPair
	Mode        []TransportMode
	Interleaved *InterleavedPair
	SSRC        string
	TTL         int
	Layers      int
	Bandwidth   int
	Destination string
	Source      string
	OtherParams map[string]string
}

// PortPair represents a pair of ports for RTP and RTCP
type PortPair struct {
	RTP  int
	RTCP int
}

// InterleavedPair represents a pair of interleaved channel IDs
type InterleavedPair struct {
	RTP  int
	RTCP int
}

// NewTransport creates a new Transport struct with default values
func NewTransport(protocol TransportProtocol) *Transport {
	return &Transport{
		Protocol:    protocol,
		OtherParams: make(map[string]string),
	}
}

// ParseTransport parses a Transport header string into a Transport struct
func ParseTransport(transportStr string) (*Transport, error) {
	parts := strings.Split(transportStr, ";")
	if len(parts) == 0 {
		return nil, fmt.Errorf("empty transport string")
	}

	transport := &Transport{
		Protocol:    TransportProtocol(parts[0]),
		OtherParams: make(map[string]string),
	}

	for i := 1; i < len(parts); i++ {
		param := strings.TrimSpace(parts[i])
		if param == "" {
			continue
		}

		if strings.HasPrefix(param, "client_port=") {
			portStr := strings.TrimPrefix(param, "client_port=")
			portPair, err := parsePortPair(portStr)
			if err != nil {
				return nil, fmt.Errorf("invalid client_port: %w", err)
			}
			transport.ClientPort = portPair
		} else if strings.HasPrefix(param, "server_port=") {
			portStr := strings.TrimPrefix(param, "server_port=")
			portPair, err := parsePortPair(portStr)
			if err != nil {
				return nil, fmt.Errorf("invalid server_port: %w", err)
			}
			transport.ServerPort = portPair
		} else if strings.HasPrefix(param, "mode=") {
			modeStr := strings.TrimPrefix(param, "mode=")
			modes := strings.Split(modeStr, ",")
			transport.Mode = make([]TransportMode, len(modes))
			for j, mode := range modes {
				transport.Mode[j] = TransportMode(strings.TrimSpace(mode))
			}
		} else if strings.HasPrefix(param, "interleaved=") {
			interleavedStr := strings.TrimPrefix(param, "interleaved=")
			interleavedPair, err := parseInterleavedPair(interleavedStr)
			if err != nil {
				return nil, fmt.Errorf("invalid interleaved: %w", err)
			}
			transport.Interleaved = interleavedPair
		} else if strings.HasPrefix(param, "ssrc=") {
			transport.SSRC = strings.TrimPrefix(param, "ssrc=")
		} else if strings.HasPrefix(param, "ttl=") {
			ttlStr := strings.TrimPrefix(param, "ttl=")
			ttl, err := strconv.Atoi(ttlStr)
			if err != nil {
				return nil, fmt.Errorf("invalid ttl: %w", err)
			}
			transport.TTL = ttl
		} else if strings.HasPrefix(param, "layers=") {
			layersStr := strings.TrimPrefix(param, "layers=")
			layers, err := strconv.Atoi(layersStr)
			if err != nil {
				return nil, fmt.Errorf("invalid layers: %w", err)
			}
			transport.Layers = layers
		} else if strings.HasPrefix(param, "bandwidth=") {
			bandwidthStr := strings.TrimPrefix(param, "bandwidth=")
			bandwidth, err := strconv.Atoi(bandwidthStr)
			if err != nil {
				return nil, fmt.Errorf("invalid bandwidth: %w", err)
			}
			transport.Bandwidth = bandwidth
		} else if strings.HasPrefix(param, "destination=") {
			transport.Destination = strings.TrimPrefix(param, "destination=")
		} else if strings.HasPrefix(param, "source=") {
			transport.Source = strings.TrimPrefix(param, "source=")
		} else {
			// Handle other parameters
			keyValue := strings.SplitN(param, "=", 2)
			if len(keyValue) == 2 {
				transport.OtherParams[keyValue[0]] = keyValue[1]
			} else {
				transport.OtherParams[keyValue[0]] = ""
			}
		}
	}

	return transport, nil
}

// parsePortPair parses a port pair string (e.g., "5000-5001")
func parsePortPair(portStr string) (*PortPair, error) {
	portParts := strings.Split(portStr, "-")
	if len(portParts) != 2 {
		return nil, fmt.Errorf("invalid port pair format: %s", portStr)
	}

	rtpPort, err := strconv.Atoi(portParts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid RTP port: %w", err)
	}

	rtcpPort, err := strconv.Atoi(portParts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid RTCP port: %w", err)
	}

	return &PortPair{
		RTP:  rtpPort,
		RTCP: rtcpPort,
	}, nil
}

// parseInterleavedPair parses an interleaved pair string (e.g., "0-1")
func parseInterleavedPair(interleavedStr string) (*InterleavedPair, error) {
	parts := strings.Split(interleavedStr, "-")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid interleaved pair format: %s", interleavedStr)
	}

	rtpChan, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid RTP channel: %w", err)
	}

	rtcpChan, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid RTCP channel: %w", err)
	}

	return &InterleavedPair{
		RTP:  rtpChan,
		RTCP: rtcpChan,
	}, nil
}

// String converts the Transport struct to its string representation
func (t *Transport) String() string {
	parts := []string{string(t.Protocol)}

	if t.ClientPort != nil {
		parts = append(parts, fmt.Sprintf("client_port=%d-%d", t.ClientPort.RTP, t.ClientPort.RTCP))
	}

	if t.ServerPort != nil {
		parts = append(parts, fmt.Sprintf("server_port=%d-%d", t.ServerPort.RTP, t.ServerPort.RTCP))
	}

	if len(t.Mode) > 0 {
		modeStrs := make([]string, len(t.Mode))
		for i, mode := range t.Mode {
			modeStrs[i] = string(mode)
		}
		parts = append(parts, fmt.Sprintf("mode=%s", strings.Join(modeStrs, ",")))
	}

	if t.Interleaved != nil {
		parts = append(parts, fmt.Sprintf("interleaved=%d-%d", t.Interleaved.RTP, t.Interleaved.RTCP))
	}

	if t.SSRC != "" {
		parts = append(parts, fmt.Sprintf("ssrc=%s", t.SSRC))
	}

	if t.TTL > 0 {
		parts = append(parts, fmt.Sprintf("ttl=%d", t.TTL))
	}

	if t.Layers > 0 {
		parts = append(parts, fmt.Sprintf("layers=%d", t.Layers))
	}

	if t.Bandwidth > 0 {
		parts = append(parts, fmt.Sprintf("bandwidth=%d", t.Bandwidth))
	}

	if t.Destination != "" {
		parts = append(parts, fmt.Sprintf("destination=%s", t.Destination))
	}

	if t.Source != "" {
		parts = append(parts, fmt.Sprintf("source=%s", t.Source))
	}

	for key, value := range t.OtherParams {
		if value != "" {
			parts = append(parts, fmt.Sprintf("%s=%s", key, value))
		} else {
			parts = append(parts, key)
		}
	}

	return strings.Join(parts, ";")
}
