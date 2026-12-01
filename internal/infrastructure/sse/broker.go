package sse

import (
	"encoding/json"
	"fmt"
	"sync"
)

// Event SSE 事件
type Event struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// Client SSE 客户端
type Client struct {
	ID      string
	UserID  string
	IsAdmin bool // 是否为管理员
	Send    chan Event
	Done    chan struct{}
}

// Broker SSE 消息代理
type Broker struct {
	clients map[string]*Client
	mu      sync.RWMutex
	stopped bool
	stop    chan struct{}
}

// NewBroker 创建消息代理
func NewBroker() *Broker {
	return &Broker{
		clients: make(map[string]*Client),
		stop:    make(chan struct{}),
	}
}

// Run 运行消息代理
func (b *Broker) Run() {
	<-b.stop
}

// Register 注册客户端
func (b *Broker) Register(client *Client) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return false
	}
	b.clients[client.ID] = client
	return true
}

// Unregister 注销客户端
func (b *Broker) Unregister(client *Client) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if registered, ok := b.clients[client.ID]; ok && registered == client {
		delete(b.clients, client.ID)
		close(client.Send)
	}
}

// Broadcast 广播事件
func (b *Broker) Broadcast(event Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.stopped {
		return
	}
	for _, client := range b.clients {
		select {
		case client.Send <- event:
		default:
		}
	}
}

// Stop wakes active streams and makes later registration and unregistration safe.
func (b *Broker) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	b.stopped = true
	close(b.stop)
	for id, client := range b.clients {
		delete(b.clients, id)
		close(client.Send)
	}
}

// BroadcastToUser 向特定用户广播
func (b *Broker) BroadcastToUser(userID string, event Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, client := range b.clients {
		if client.UserID == userID {
			select {
			case client.Send <- event:
			default:
			}
		}
	}
}

// BroadcastToAdmins 仅向管理员广播事件
func (b *Broker) BroadcastToAdmins(event Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, client := range b.clients {
		if client.IsAdmin {
			select {
			case client.Send <- event:
			default:
			}
		}
	}
}

// ClientCount 获取客户端数量
func (b *Broker) ClientCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.clients)
}

// AdminClientCount 获取管理员客户端数量
func (b *Broker) AdminClientCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	count := 0
	for _, client := range b.clients {
		if client.IsAdmin {
			count++
		}
	}
	return count
}

// FormatEvent 格式化 SSE 事件
func FormatEvent(event Event) string {
	data, _ := json.Marshal(event.Data)
	return fmt.Sprintf("event: %s\ndata: %s\n\n", event.Type, string(data))
}

// NewEvent 创建事件
func NewEvent(eventType string, data interface{}) Event {
	return Event{
		Type: eventType,
		Data: data,
	}
}

// 预定义事件类型
const (
	// Task 事件
	EventTypeTaskQueue = "TaskQueueStatus"

	// Library 事件
	EventTypeLibraryAdded   = "LibraryAdded"
	EventTypeLibraryChanged = "LibraryChanged"
	EventTypeLibraryDeleted = "LibraryDeleted"
	EventTypeLibraryScanned = "LibraryScanCompleted"

	// Series 事件
	EventTypeSeriesAdded   = "SeriesAdded"
	EventTypeSeriesChanged = "SeriesChanged"
	EventTypeSeriesDeleted = "SeriesDeleted"

	// Book 事件
	EventTypeBookAdded    = "BookAdded"
	EventTypeBookChanged  = "BookChanged"
	EventTypeBookDeleted  = "BookDeleted"
	EventTypeBookImported = "BookImported"

	// Collection 事件
	EventTypeCollectionAdded   = "CollectionAdded"
	EventTypeCollectionChanged = "CollectionChanged"
	EventTypeCollectionDeleted = "CollectionDeleted"

	// ReadList 事件
	EventTypeReadListAdded   = "ReadListAdded"
	EventTypeReadListChanged = "ReadListChanged"
	EventTypeReadListDeleted = "ReadListDeleted"

	// ReadProgress 事件
	EventTypeReadProgressChanged  = "ReadProgressChanged"
	EventTypeReadProgressDeleted  = "ReadProgressDeleted"
	EventTypeReadProgressSChanged = "ReadProgressSeriesChanged"
	EventTypeReadProgressSDeleted = "ReadProgressSeriesDeleted"

	// Thumbnail 事件
	EventTypeThumbnailBookAdded             = "ThumbnailBookAdded"
	EventTypeThumbnailBookDeleted           = "ThumbnailBookDeleted"
	EventTypeThumbnailSeriesAdded           = "ThumbnailSeriesAdded"
	EventTypeThumbnailSeriesDeleted         = "ThumbnailSeriesDeleted"
	EventTypeThumbnailSeriesCollectionAdded = "ThumbnailSeriesCollectionAdded"
	EventTypeThumbnailCollectionDeleted     = "ThumbnailSeriesCollectionDeleted"
	EventTypeThumbnailReadListAdded         = "ThumbnailReadListAdded"
	EventTypeThumbnailReadListDeleted       = "ThumbnailReadListDeleted"

	// Session 事件
	EventTypeSessionExpired = "SessionExpired"
)
