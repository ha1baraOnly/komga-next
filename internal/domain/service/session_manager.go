package service

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// SessionManager 用户会话管理器
type SessionManager struct {
	sessions     map[string]*Session
	mutex        sync.RWMutex
	maxAge       time.Duration
	cleanupTimer *time.Ticker
}

// Session 用户会话
type Session struct {
	ID        string
	UserID    string
	Token     string
	CreatedAt time.Time
	ExpiresAt time.Time
	LastUsed  time.Time
	UserAgent string
	IPAddress string
}

// NewSessionManager 创建会话管理器
func NewSessionManager(maxAge time.Duration) *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]*Session),
		maxAge:   maxAge,
	}

	// 启动清理定时器
	sm.cleanupTimer = time.NewTicker(time.Hour)
	go sm.cleanupLoop()

	return sm
}

// cleanupLoop 定期清理过期会话
func (sm *SessionManager) cleanupLoop() {
	for range sm.cleanupTimer.C {
		sm.CleanupExpired()
	}
}

// Stop 停止会话管理器
func (sm *SessionManager) Stop() {
	if sm.cleanupTimer != nil {
		sm.cleanupTimer.Stop()
	}
}

// CreateSession 创建新会话
func (sm *SessionManager) CreateSession(userID, userAgent, ipAddress string) (*Session, error) {
	token, err := generateToken(32)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	session := &Session{
		ID:        generateSessionID(),
		UserID:    userID,
		Token:     token,
		CreatedAt: now,
		ExpiresAt: now.Add(sm.maxAge),
		LastUsed:  now,
		UserAgent: userAgent,
		IPAddress: ipAddress,
	}

	sm.mutex.Lock()
	sm.sessions[session.Token] = session
	sm.mutex.Unlock()

	return session, nil
}

// GetSession 根据令牌获取会话
func (sm *SessionManager) GetSession(token string) *Session {
	sm.mutex.RLock()
	session, exists := sm.sessions[token]
	sm.mutex.RUnlock()

	if !exists {
		return nil
	}

	// 检查是否过期
	if time.Now().After(session.ExpiresAt) {
		sm.DeleteSession(token)
		return nil
	}

	return session
}

// RefreshSession 刷新会话
func (sm *SessionManager) RefreshSession(token string) bool {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	session, exists := sm.sessions[token]
	if !exists {
		return false
	}

	session.LastUsed = time.Now()
	session.ExpiresAt = time.Now().Add(sm.maxAge)
	return true
}

// DeleteSession 删除会话
func (sm *SessionManager) DeleteSession(token string) {
	sm.mutex.Lock()
	delete(sm.sessions, token)
	sm.mutex.Unlock()
}

// DeleteUserSessions 删除用户的所有会话
func (sm *SessionManager) DeleteUserSessions(userID string) int {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	var toDelete []string
	for token, session := range sm.sessions {
		if session.UserID == userID {
			toDelete = append(toDelete, token)
		}
	}

	for _, token := range toDelete {
		delete(sm.sessions, token)
	}

	return len(toDelete)
}

// CleanupExpired 清理过期会话
func (sm *SessionManager) CleanupExpired() int {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	now := time.Now()
	var toDelete []string
	for token, session := range sm.sessions {
		if now.After(session.ExpiresAt) {
			toDelete = append(toDelete, token)
		}
	}

	for _, token := range toDelete {
		delete(sm.sessions, token)
	}

	return len(toDelete)
}

// GetUserSessions 获取用户的所有会话
func (sm *SessionManager) GetUserSessions(userID string) []*Session {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	var result []*Session
	for _, session := range sm.sessions {
		if session.UserID == userID {
			result = append(result, session)
		}
	}
	return result
}

// GetActiveSessionCount 获取活跃会话数量
func (sm *SessionManager) GetActiveSessionCount() int {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()
	return len(sm.sessions)
}

// ValidateSession 验证会话
func (sm *SessionManager) ValidateSession(token string) (string, bool) {
	session := sm.GetSession(token)
	if session == nil {
		return "", false
	}
	return session.UserID, true
}

// generateToken 生成随机令牌
func generateToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

// generateSessionID 生成会话 ID
func generateSessionID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return base64.URLEncoding.EncodeToString(bytes)
}

// GetStats 获取会话统计
func (sm *SessionManager) GetStats() map[string]interface{} {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	userCount := make(map[string]int)
	for _, session := range sm.sessions {
		userCount[session.UserID]++
	}

	return map[string]interface{}{
		"total_sessions": len(sm.sessions),
		"unique_users":   len(userCount),
	}
}
