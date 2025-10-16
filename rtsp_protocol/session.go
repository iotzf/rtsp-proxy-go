package rtsp_protocol

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"
)

// Session represents an RTSP session
type Session struct {
	ID        string            // Unique session identifier
	CreatedAt time.Time         // Time when the session was created
	ExpiresAt time.Time         // Time when the session will expire
	Timeout   time.Duration     // Session timeout duration
	Transports []*Transport      // Transport information for this session
	MediaURLs  []string          // URLs of the media streams in this session
	State      SessionState      // Current state of the session
	Attributes map[string]interface{} // Custom attributes for the session
	Mutex      sync.RWMutex      // Mutex for thread-safe operations
}

// SessionState represents the state of an RTSP session
type SessionState string

const (
	SessionStateInit    SessionState = "init"
	SessionStateReady   SessionState = "ready"
	SessionStatePlaying SessionState = "playing"
	SessionStatePaused  SessionState = "paused"
	SessionStateClosed  SessionState = "closed"
)

// SessionManager manages RTSP sessions
type SessionManager struct {
	sessions map[string]*Session
	mutex    sync.RWMutex
}

// NewSessionManager creates a new session manager
func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*Session),
	}
}

// NewSession creates a new RTSP session with a random ID and default timeout
func NewSession() (*Session, error) {
	id, err := generateSessionID()
	if err != nil {
		return nil, fmt.Errorf("failed to generate session ID: %w", err)
	}

	now := time.Now()
	timeout := 60 * time.Second // Default timeout is 60 seconds

	session := &Session{
		ID:         id,
		CreatedAt:  now,
		ExpiresAt:  now.Add(timeout),
		Timeout:    timeout,
		Transports: []*Transport{},
		MediaURLs:  []string{},
		State:      SessionStateInit,
		Attributes: make(map[string]interface{}),
	}

	return session, nil
}

// generateSessionID generates a random session ID
func generateSessionID() (string, error) {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", b), nil
}

// AddSession adds a session to the manager
func (sm *SessionManager) AddSession(session *Session) {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()
	sm.sessions[session.ID] = session
}

// GetSession retrieves a session by ID
func (sm *SessionManager) GetSession(id string) (*Session, bool) {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()
	session, exists := sm.sessions[id]
	return session, exists
}

// RemoveSession removes a session by ID
func (sm *SessionManager) RemoveSession(id string) {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()
	delete(sm.sessions, id)
}

// UpdateSession updates a session in the manager
func (sm *SessionManager) UpdateSession(session *Session) {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()
	sm.sessions[session.ID] = session
}

// ExtendTimeout extends the session timeout
func (s *Session) ExtendTimeout() {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.ExpiresAt = time.Now().Add(s.Timeout)
}

// SetTimeout sets the session timeout
func (s *Session) SetTimeout(timeout time.Duration) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.Timeout = timeout
	s.ExpiresAt = time.Now().Add(timeout)
}

// IsExpired checks if the session has expired
func (s *Session) IsExpired() bool {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return time.Now().After(s.ExpiresAt)
}

// AddTransport adds a transport to the session
func (s *Session) AddTransport(transport *Transport) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.Transports = append(s.Transports, transport)
}

// AddMediaURL adds a media URL to the session
func (s *Session) AddMediaURL(url string) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.MediaURLs = append(s.MediaURLs, url)
}

// SetState sets the session state
func (s *Session) SetState(state SessionState) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.State = state
}

// SetAttribute sets a custom attribute on the session
func (s *Session) SetAttribute(key string, value interface{}) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	s.Attributes[key] = value
}

// GetAttribute gets a custom attribute from the session
func (s *Session) GetAttribute(key string) (interface{}, bool) {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	value, exists := s.Attributes[key]
	return value, exists
}

// CleanupExpiredSessions removes expired sessions from the manager
func (sm *SessionManager) CleanupExpiredSessions() int {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	removed := 0
	now := time.Now()

	for id, session := range sm.sessions {
		session.Mutex.RLock()
		expired := now.After(session.ExpiresAt)
		session.Mutex.RUnlock()

		if expired {
			delete(sm.sessions, id)
			removed++
		}
	}

	return removed
}

// StartCleanupWorker starts a background worker that periodically cleans up expired sessions
func (sm *SessionManager) StartCleanupWorker(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			<-ticker.C
			removed := sm.CleanupExpiredSessions()
			if removed > 0 {
				// Optional: log the number of removed sessions
			}
		}
	}()
}