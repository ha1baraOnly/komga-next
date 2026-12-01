package session

import (
	"log/slog"
	"sync"
)

// SessionEventType 会话事件类型
type SessionEventType string

const (
	// SessionCreated 会话创建事件
	SessionCreated SessionEventType = "SESSION_CREATED"
	// SessionDestroyed 会话销毁事件
	SessionDestroyed SessionEventType = "SESSION_DESTROYED"
	// SessionExpired 会话过期事件
	SessionExpired SessionEventType = "SESSION_EXPIRED"
	// SessionRefreshed 会话刷新事件
	SessionRefreshed SessionEventType = "SESSION_REFRESHED"
)

// SessionEvent 会话事件
type SessionEvent struct {
	Type      SessionEventType
	SessionID string
	UserID    string
}

// SessionEventHandler 会话事件处理函数
type SessionEventHandler func(event SessionEvent)

// SessionListener 会话事件监听器
type SessionListener struct {
	handlers []SessionEventHandler
	mutex    sync.RWMutex
	logger   *slog.Logger
}

// NewSessionListener 创建会话监听器
func NewSessionListener(logger *slog.Logger) *SessionListener {
	if logger == nil {
		logger = slog.Default()
	}
	return &SessionListener{
		handlers: make([]SessionEventHandler, 0),
		logger:   logger,
	}
}

// RegisterHandler 注册事件处理器
func (l *SessionListener) RegisterHandler(handler SessionEventHandler) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.handlers = append(l.handlers, handler)
}

// EmitEvent 发送会话事件
func (l *SessionListener) EmitEvent(event SessionEvent) {
	// 记录事件日志
	l.logger.Debug("session event",
		"type", event.Type,
		"sessionId", event.SessionID,
		"userId", event.UserID,
	)

	// 异步通知所有处理器
	l.mutex.RLock()
	handlers := make([]SessionEventHandler, len(l.handlers))
	copy(handlers, l.handlers)
	l.mutex.RUnlock()

	for _, handler := range handlers {
		go func(h SessionEventHandler) {
			defer func() {
				if r := recover(); r != nil {
					l.logger.Error("session event handler panic",
						"error", r,
						"type", event.Type,
					)
				}
			}()
			h(event)
		}(handler)
	}
}

// OnSessionCreated 发送会话创建事件
func (l *SessionListener) OnSessionCreated(sessionID, userID string) {
	l.EmitEvent(SessionEvent{
		Type:      SessionCreated,
		SessionID: sessionID,
		UserID:    userID,
	})
}

// OnSessionDestroyed 发送会话销毁事件
func (l *SessionListener) OnSessionDestroyed(sessionID, userID string) {
	l.EmitEvent(SessionEvent{
		Type:      SessionDestroyed,
		SessionID: sessionID,
		UserID:    userID,
	})
}

// OnSessionExpired 发送会话过期事件
func (l *SessionListener) OnSessionExpired(sessionID, userID string) {
	l.EmitEvent(SessionEvent{
		Type:      SessionExpired,
		SessionID: sessionID,
		UserID:    userID,
	})
}

// OnSessionRefreshed 发送会话刷新事件
func (l *SessionListener) OnSessionRefreshed(sessionID, userID string) {
	l.EmitEvent(SessionEvent{
		Type:      SessionRefreshed,
		SessionID: sessionID,
		UserID:    userID,
	})
}
