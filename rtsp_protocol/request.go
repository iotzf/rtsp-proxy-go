package rtsp_protocol

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Request represents an RTSP request
type Request struct {
	Method  string            // The RTSP method (e.g., DESCRIBE, SETUP, PLAY)
	URL     string            // The request URL
	Version string            // The RTSP version (e.g., RTSP/1.0)
	Headers map[string]string // Request headers
	Body    []byte            // Request body
}

// NewRequest creates a new RTSP request
func NewRequest(method, url string) *Request {
	return &Request{
		Method:  method,
		URL:     url,
		Version: RTSPVersion1_0,
		Headers: make(map[string]string),
		Body:    []byte{},
	}
}

// SetHeader sets a header field in the request
func (r *Request) SetHeader(key, value string) {
	r.Headers[key] = value
}

// GetHeader gets a header field from the request
func (r *Request) GetHeader(key string) (string, bool) {
	value, exists := r.Headers[key]
	return value, exists
}

// SetBody sets the request body
func (r *Request) SetBody(body []byte) {
	r.Body = body
	r.SetHeader(HeaderContentLength, strconv.Itoa(len(body)))
}

// String converts the request to its string representation
func (r *Request) String() string {
	var buffer bytes.Buffer

	// Write request line
	buffer.WriteString(fmt.Sprintf("%s %s %s\r\n", r.Method, r.URL, r.Version))

	// Write headers
	for key, value := range r.Headers {
		buffer.WriteString(fmt.Sprintf("%s: %s\r\n", key, value))
	}

	// Write separator between headers and body
	buffer.WriteString("\r\n")

	// Write body
	buffer.Write(r.Body)

	return buffer.String()
}

// ParseRequest parses an RTSP request from a byte array
func ParseRequest(data []byte) (*Request, error) {
	r := &Request{
		Headers: make(map[string]string),
	}

	reader := bufio.NewReader(bytes.NewReader(data))

	// Read request line
	requestLine, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read request line: %w", err)
	}

	requestLine = strings.TrimSpace(requestLine)
	parts := strings.Split(requestLine, " ")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid request line: %s", requestLine)
	}

	r.Method = parts[0]
	r.URL = parts[1]
	r.Version = parts[2]

	// Read headers
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("failed to read header: %w", err)
		}

		line = strings.TrimSpace(line)
		if line == "" {
			break // End of headers
		}

		headerParts := strings.SplitN(line, ":", 2)
		if len(headerParts) != 2 {
			return nil, fmt.Errorf("invalid header line: %s", line)
		}

		key := strings.TrimSpace(headerParts[0])
		value := strings.TrimSpace(headerParts[1])
		r.Headers[key] = value
	}

	// Read body if Content-Length is specified
	if contentLengthStr, exists := r.Headers[HeaderContentLength]; exists {
		contentLength, err := strconv.Atoi(contentLengthStr)
		if err != nil {
			return nil, fmt.Errorf("invalid Content-Length: %s", contentLengthStr)
		}

		r.Body = make([]byte, contentLength)
		_, err = reader.Read(r.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read body: %w", err)
		}
	}

	return r, nil
}

// SetCSeq sets the CSeq header which is required for all RTSP requests
func (r *Request) SetCSeq(cseq int) {
	r.SetHeader(HeaderCSeq, strconv.Itoa(cseq))
}

// SetSession sets the Session header for requests that require it
func (r *Request) SetSession(sessionID string) {
	r.SetHeader(HeaderSession, sessionID)
}
