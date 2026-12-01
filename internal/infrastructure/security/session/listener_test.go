package session

import (
	"sync"
	"testing"
	"time"
)

func TestNewSessionListener(t *testing.T) {
	listener := NewSessionListener(nil)
	if listener == nil {
		t.Fatal("expected non-nil listener")
	}
	if len(listener.handlers) != 0 {
		t.Error("expected empty handlers")
	}
}

func TestSessionListener_RegisterHandler(t *testing.T) {
	listener := NewSessionListener(nil)

	listener.RegisterHandler(func(event SessionEvent) {
		_ = event // Use event to avoid unused warning
	})

	if len(listener.handlers) != 1 {
		t.Errorf("expected 1 handler, got %d", len(listener.handlers))
	}
}

func TestSessionListener_EmitEvent(t *testing.T) {
	listener := NewSessionListener(nil)

	var receivedEvent SessionEvent
	var wg sync.WaitGroup
	wg.Add(1)

	listener.RegisterHandler(func(event SessionEvent) {
		receivedEvent = event
		wg.Done()
	})

	testEvent := SessionEvent{
		Type:      SessionCreated,
		SessionID: "test-session-id",
		UserID:    "test-user-id",
	}

	listener.EmitEvent(testEvent)

	// 等待异步处理完成
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// 成功
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event handler")
	}

	if receivedEvent.Type != SessionCreated {
		t.Errorf("expected SessionCreated, got %s", receivedEvent.Type)
	}
	if receivedEvent.SessionID != "test-session-id" {
		t.Errorf("expected test-session-id, got %s", receivedEvent.SessionID)
	}
	if receivedEvent.UserID != "test-user-id" {
		t.Errorf("expected test-user-id, got %s", receivedEvent.UserID)
	}
}

func TestSessionListener_MultipleHandlers(t *testing.T) {
	listener := NewSessionListener(nil)

	var counter int
	var mutex sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < 3; i++ {
		wg.Add(1)
		listener.RegisterHandler(func(event SessionEvent) {
			mutex.Lock()
			counter++
			mutex.Unlock()
			wg.Done()
		})
	}

	listener.EmitEvent(SessionEvent{
		Type:      SessionCreated,
		SessionID: "test",
		UserID:    "user",
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// 成功
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event handlers")
	}

	if counter != 3 {
		t.Errorf("expected 3 handler calls, got %d", counter)
	}
}

func TestSessionListener_PanicRecovery(t *testing.T) {
	listener := NewSessionListener(nil)

	var wg sync.WaitGroup
	wg.Add(2)

	// 添加一个会 panic 的处理器
	listener.RegisterHandler(func(event SessionEvent) {
		defer wg.Done()
		panic("test panic")
	})

	// 添加一个正常的处理器
	handlerCalled := false
	listener.RegisterHandler(func(event SessionEvent) {
		defer wg.Done()
		handlerCalled = true
	})

	listener.EmitEvent(SessionEvent{
		Type:      SessionCreated,
		SessionID: "test",
		UserID:    "user",
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// 成功
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event handlers")
	}

	if !handlerCalled {
		t.Error("expected normal handler to be called despite panic in other handler")
	}
}

func TestSessionListener_HelperMethods(t *testing.T) {
	listener := NewSessionListener(nil)

	var events []SessionEvent
	var mutex sync.Mutex
	var wg sync.WaitGroup

	listener.RegisterHandler(func(event SessionEvent) {
		mutex.Lock()
		events = append(events, event)
		mutex.Unlock()
		wg.Done()
	})

	tests := []struct {
		name         string
		callFunc     func()
		expectedType SessionEventType
	}{
		{"OnSessionCreated", func() { listener.OnSessionCreated("s1", "u1") }, SessionCreated},
		{"OnSessionDestroyed", func() { listener.OnSessionDestroyed("s2", "u2") }, SessionDestroyed},
		{"OnSessionExpired", func() { listener.OnSessionExpired("s3", "u3") }, SessionExpired},
		{"OnSessionRefreshed", func() { listener.OnSessionRefreshed("s4", "u4") }, SessionRefreshed},
	}

	for _, tt := range tests {
		wg.Add(1)
		tt.callFunc()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// 成功
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event handlers")
	}

	if len(events) != 4 {
		t.Errorf("expected 4 events, got %d", len(events))
	}

	// 验证事件类型（顺序可能不同，因为是异步的）
	typeCount := make(map[SessionEventType]int)
	for _, event := range events {
		typeCount[event.Type]++
	}

	for _, tt := range tests {
		if typeCount[tt.expectedType] != 1 {
			t.Errorf("expected 1 %s event, got %d", tt.expectedType, typeCount[tt.expectedType])
		}
	}
}

func TestSessionEventType_Constants(t *testing.T) {
	tests := []struct {
		eventType SessionEventType
		expected  string
	}{
		{SessionCreated, "SESSION_CREATED"},
		{SessionDestroyed, "SESSION_DESTROYED"},
		{SessionExpired, "SESSION_EXPIRED"},
		{SessionRefreshed, "SESSION_REFRESHED"},
	}

	for _, tt := range tests {
		if string(tt.eventType) != tt.expected {
			t.Errorf("expected %s, got %s", tt.expected, tt.eventType)
		}
	}
}
