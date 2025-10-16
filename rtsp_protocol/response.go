package rtsp_protocol

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Response represents an RTSP response
type Response struct {
	Version  string            // The RTSP version (e.g., RTSP/1.0)
	Status   int               // The status code (e.g., 200, 404)
	Reason   string            // The reason phrase (e.g., OK, Not Found)
	Headers  map[string]string // Response headers
	Body     []byte            // Response body
}

// NewResponse creates a new RTSP response with the given status code
func NewResponse(statusCode int) *Response {
	r := &Response{
		Version: RTSPVersion1_0,
		Status:  statusCode,
		Reason:  getReasonPhrase(statusCode),
		Headers: make(map[string]string),
		Body:    []byte{},
	}
	return r
}

// getReasonPhrase returns the standard reason phrase for a status code
func getReasonPhrase(statusCode int) string {
	reasons := map[int]string{
		StatusContinue:          "Continue",
		StatusOK:                "OK",
		StatusCreated:           "Created",
		StatusLowOnStorageSpace: "Low on Storage Space",
		StatusMultipleChoices:   "Multiple Choices",
		StatusMovedPermanently:  "Moved Permanently",
		StatusFound:             "Found",
		StatusSeeOther:          "See Other",
		StatusNotModified:       "Not Modified",
		StatusUseProxy:          "Use Proxy",
		StatusBadRequest:        "Bad Request",
		StatusUnauthorized:      "Unauthorized",
		StatusPaymentRequired:   "Payment Required",
		StatusForbidden:         "Forbidden",
		StatusNotFound:          "Not Found",
		StatusMethodNotAllowed:  "Method Not Allowed",
		StatusNotAcceptable:     "Not Acceptable",
		StatusProxyAuthRequired: "Proxy Authentication Required",
		StatusRequestTimeout:    "Request Timeout",
		StatusConflict:          "Conflict",
		StatusGone:              "Gone",
		StatusLengthRequired:    "Length Required",
		StatusPreconditionFailed: "Precondition Failed",
		StatusRequestEntityTooLarge: "Request Entity Too Large",
		StatusRequestURITooLong: "Request-URI Too Long",
		StatusUnsupportedMediaType: "Unsupported Media Type",
		StatusBadExtension:      "Bad Extension",
		StatusInvalidParameter:  "Invalid Parameter",
		StatusNotEnoughBandwidth: "Not Enough Bandwidth",
		StatusSessionNotFound:   "Session Not Found",
		StatusMethodNotValidInThisState: "Method Not Valid in This State",
		StatusHeaderFieldNotValidForResource: "Header Field Not Valid for Resource",
		StatusInvalidRange:      "Invalid Range",
		StatusParameterIsReadOnly: "Parameter Is Read-Only",
		StatusAggregateOperationNotAllowed: "Aggregate Operation Not Allowed",
		StatusOnlyAggregateOperationAllowed: "Only Aggregate Operation Allowed",
		StatusUnsupportedTransport: "Unsupported Transport",
		StatusDestinationUnreachable: "Destination Unreachable",
		StatusInternalServerError: "Internal Server Error",
		StatusNotImplemented:    "Not Implemented",
		StatusBadGateway:        "Bad Gateway",
		StatusServiceUnavailable: "Service Unavailable",
		StatusGatewayTimeout:    "Gateway Timeout",
		StatusRTSPVersionNotSupported: "RTSP Version Not Supported",
	}

	if reason, ok := reasons[statusCode]; ok {
		return reason
	}
	return "Unknown"
}

// SetHeader sets a header field in the response
func (r *Response) SetHeader(key, value string) {
	r.Headers[key] = value
}

// GetHeader gets a header field from the response
func (r *Response) GetHeader(key string) (string, bool) {
	value, exists := r.Headers[key]
	return value, exists
}

// SetBody sets the response body
func (r *Response) SetBody(body []byte) {
	r.Body = body
	r.SetHeader(HeaderContentLength, strconv.Itoa(len(body)))
}

// String converts the response to its string representation
func (r *Response) String() string {
	var buffer bytes.Buffer

	// Write status line
	buffer.WriteString(fmt.Sprintf("%s %d %s\r\n", r.Version, r.Status, r.Reason))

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

// ParseResponse parses an RTSP response from a byte array
func ParseResponse(data []byte) (*Response, error) {
	r := &Response{
		Headers: make(map[string]string),
	}

	reader := bufio.NewReader(bytes.NewReader(data))

	// Read status line
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read status line: %w", err)
	}

	statusLine = strings.TrimSpace(statusLine)
	parts := strings.Split(statusLine, " ")
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid status line: %s", statusLine)
	}

	r.Version = parts[0]
	statusCode, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid status code: %s", parts[1])
	}
	r.Status = statusCode
	r.Reason = strings.Join(parts[2:], " ")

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

// SetCSeq sets the CSeq header to match the corresponding request
func (r *Response) SetCSeq(cseq int) {
	r.SetHeader(HeaderCSeq, strconv.Itoa(cseq))
}

// SetSession sets the Session header in the response
func (r *Response) SetSession(sessionID string, timeout ...int) {
	if len(timeout) > 0 {
		r.SetHeader(HeaderSession, fmt.Sprintf("%s;timeout=%d", sessionID, timeout[0]))
	} else {
		r.SetHeader(HeaderSession, sessionID)
	}
}