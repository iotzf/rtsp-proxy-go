package rtsp_protocol

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Dial establishes a connection to an RTSP server
func Dial(addr string) (*Connection, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return NewConnection(conn), nil
}

// Connection represents an RTSP connection
type Connection struct {
	Conn               net.Conn
	Reader             *bufio.Reader
	Writer             *bufio.Writer
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	Mutex              sync.Mutex
	Closed             bool
	InterleavedHandler InterleavedDataHandler
}

// InterleavedDataHandler is a callback for handling interleaved RTP/RTCP data
type InterleavedDataHandler func(channelID byte, data []byte)

// NewConnection creates a new RTSP connection from a net.Conn
func NewConnection(conn net.Conn) *Connection {
	return &Connection{
		Conn:         conn,
		Reader:       bufio.NewReader(conn),
		Writer:       bufio.NewWriter(conn),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		Closed:       false,
	}
}

// SetInterleavedHandler sets the handler for interleaved RTP/RTCP data
func (c *Connection) SetInterleavedHandler(handler InterleavedDataHandler) {
	c.InterleavedHandler = handler
}

// SendRequest sends an RTSP request over the connection
func (c *Connection) SendRequest(req *Request) error {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	if c.Closed {
		return fmt.Errorf("connection closed")
	}

	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.WriteTimeout)); err != nil {
		return fmt.Errorf("failed to set write deadline: %w", err)
	}

	requestStr := req.String()
	if _, err := c.Writer.WriteString(requestStr); err != nil {
		return fmt.Errorf("failed to write request: %w", err)
	}

	if err := c.Writer.Flush(); err != nil {
		return fmt.Errorf("failed to flush writer: %w", err)
	}

	return nil
}

// SendResponse sends an RTSP response over the connection
func (c *Connection) SendResponse(resp *Response) error {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	if c.Closed {
		return fmt.Errorf("connection closed")
	}

	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.WriteTimeout)); err != nil {
		return fmt.Errorf("failed to set write deadline: %w", err)
	}

	responseStr := resp.String()
	if _, err := c.Writer.WriteString(responseStr); err != nil {
		return fmt.Errorf("failed to write response: %w", err)
	}

	if err := c.Writer.Flush(); err != nil {
		return fmt.Errorf("failed to flush writer: %w", err)
	}

	return nil
}

// ReceiveMessage reads an RTSP message (request or response) from the connection
func (c *Connection) ReceiveMessage() ([]byte, error) {
	if c.Closed {
		return nil, fmt.Errorf("connection closed")
	}

	if err := c.Conn.SetReadDeadline(time.Now().Add(c.ReadTimeout)); err != nil {
		return nil, fmt.Errorf("failed to set read deadline: %w", err)
	}

	// Check for interleaved data first
	peek, err := c.Reader.Peek(1)
	if err != nil {
		return nil, fmt.Errorf("failed to peek: %w", err)
	}

	// If the first byte is 0x24, it's interleaved data
	if peek[0] == 0x24 {
		return c.readInterleavedData()
	}

	// Otherwise, read a regular RTSP message
	return c.readRTSPMessage()
}

// readRTSPMessage reads a regular RTSP message (request or response)
func (c *Connection) readRTSPMessage() ([]byte, error) {
	var buffer bytes.Buffer
	foundEmptyLine := false

	for {
		line, err := c.Reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("failed to read line: %w", err)
		}

		buffer.WriteString(line)

		// Check for empty line indicating end of headers
		if line == "\r\n" || line == "\n" {
			foundEmptyLine = true
			break
		}
	}

	// If we didn't find an empty line, the message is invalid
	if !foundEmptyLine {
		return nil, fmt.Errorf("invalid RTSP message: missing empty line after headers")
	}

	// Parse Content-Length header to read the body
	headers := buffer.Bytes()
	contentLength := 0

	// Simple header parsing to find Content-Length
	headerLines := bytes.Split(headers, []byte{'\n'})
	for _, line := range headerLines {
		if bytes.HasPrefix(bytes.ToLower(line), []byte("content-length:")) {
			parts := bytes.SplitN(line, []byte{':'}, 2)
			if len(parts) == 2 {
				fmt.Sscanf(string(bytes.TrimSpace(parts[1])), "%d", &contentLength)
			}
			break
		}
	}

	// Read the body if Content-Length is greater than 0
	if contentLength > 0 {
		body := make([]byte, contentLength)
		if _, err := io.ReadFull(c.Reader, body); err != nil {
			return nil, fmt.Errorf("failed to read body: %w", err)
		}
		buffer.Write(body)
	}

	return buffer.Bytes(), nil
}

// readInterleavedData reads interleaved RTP/RTCP data
func (c *Connection) readInterleavedData() ([]byte, error) {
	// Interleaved data format: $<channel><size1><size2><data>
	// Where size1 and size2 are big-endian bytes representing the length of data

	// Read the channel byte
	channelBuf := make([]byte, 1)
	if _, err := io.ReadFull(c.Reader, channelBuf); err != nil {
		return nil, fmt.Errorf("failed to read channel: %w", err)
	}
	channelID := channelBuf[0]

	// Read the 2-byte length
	sizeBuf := make([]byte, 2)
	if _, err := io.ReadFull(c.Reader, sizeBuf); err != nil {
		return nil, fmt.Errorf("failed to read size: %w", err)
	}
	size := int(binary.BigEndian.Uint16(sizeBuf))

	// Read the data
	data := make([]byte, size)
	if _, err := io.ReadFull(c.Reader, data); err != nil {
		return nil, fmt.Errorf("failed to read interleaved data: %w", err)
	}

	// Handle the interleaved data if a handler is set
	if c.InterleavedHandler != nil {
		c.InterleavedHandler(channelID, data)
	}

	// Return the raw interleaved data (including $, channel, and size)
	raw := make([]byte, 4+size)
	raw[0] = 0x24
	raw[1] = channelID
	binary.BigEndian.PutUint16(raw[2:4], uint16(size))
	copy(raw[4:], data)

	return raw, nil
}

// SendInterleavedData sends interleaved RTP/RTCP data
func (c *Connection) SendInterleavedData(channelID byte, data []byte) error {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	if c.Closed {
		return fmt.Errorf("connection closed")
	}

	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.WriteTimeout)); err != nil {
		return fmt.Errorf("failed to set write deadline: %w", err)
	}

	// Write the interleaved data header: $<channel><size1><size2>
	if _, err := c.Writer.Write([]byte{0x24}); err != nil {
		return fmt.Errorf("failed to write interleaved marker: %w", err)
	}

	if _, err := c.Writer.Write([]byte{channelID}); err != nil {
		return fmt.Errorf("failed to write channel ID: %w", err)
	}

	sizeBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(sizeBuf, uint16(len(data)))
	if _, err := c.Writer.Write(sizeBuf); err != nil {
		return fmt.Errorf("failed to write data size: %w", err)
	}

	// Write the actual data
	if _, err := c.Writer.Write(data); err != nil {
		return fmt.Errorf("failed to write interleaved data: %w", err)
	}

	if err := c.Writer.Flush(); err != nil {
		return fmt.Errorf("failed to flush writer: %w", err)
	}

	return nil
}

// Close closes the connection
func (c *Connection) Close() error {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	if c.Closed {
		return nil
	}

	c.Closed = true
	return c.Conn.Close()
}

// RemoteAddr returns the remote network address
func (c *Connection) RemoteAddr() net.Addr {
	return c.Conn.RemoteAddr()
}

// LocalAddr returns the local network address
func (c *Connection) LocalAddr() net.Addr {
	return c.Conn.LocalAddr()
}
