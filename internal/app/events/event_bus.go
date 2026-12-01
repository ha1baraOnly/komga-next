// Package events 提供应用程序事件系统
package events

import (
	"context"
	"log/slog"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// EventHandler 事件处理函数
type EventHandler func(ctx context.Context, event model.DomainEvent)

// EventBus 异步事件总线
type EventBus struct {
	handlers       map[model.DomainEventType][]EventHandler
	globalHandlers []EventHandler
	mutex          sync.RWMutex
	logger         *slog.Logger
	workerPool     int
	eventQueue     chan eventWrapper
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

type eventWrapper struct {
	ctx   context.Context
	event model.DomainEvent
}

// EventBusConfig 事件总线配置
type EventBusConfig struct {
	// WorkerPoolSize 工作协程池大小
	WorkerPoolSize int
	// QueueSize 事件队列大小
	QueueSize int
	// Logger 日志记录器
	Logger *slog.Logger
}

// DefaultEventBusConfig 默认事件总线配置
func DefaultEventBusConfig() *EventBusConfig {
	return &EventBusConfig{
		WorkerPoolSize: 4,
		QueueSize:      1000,
		Logger:         slog.Default(),
	}
}

// NewEventBus 创建异步事件总线
func NewEventBus(config *EventBusConfig) *EventBus {
	if config == nil {
		config = DefaultEventBusConfig()
	}
	if config.WorkerPoolSize <= 0 {
		config.WorkerPoolSize = 4
	}
	if config.QueueSize <= 0 {
		config.QueueSize = 1000
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}

	ctx, cancel := context.WithCancel(context.Background())

	bus := &EventBus{
		handlers:       make(map[model.DomainEventType][]EventHandler),
		globalHandlers: make([]EventHandler, 0),
		logger:         config.Logger,
		workerPool:     config.WorkerPoolSize,
		eventQueue:     make(chan eventWrapper, config.QueueSize),
		ctx:            ctx,
		cancel:         cancel,
	}

	// 启动工作协程池
	for i := 0; i < config.WorkerPoolSize; i++ {
		bus.wg.Add(1)
		go bus.worker(i)
	}

	return bus
}

// worker 工作协程
func (bus *EventBus) worker(id int) {
	defer bus.wg.Done()

	bus.logger.Debug("event bus worker started", "workerId", id)

	for {
		select {
		case <-bus.ctx.Done():
			bus.logger.Debug("event bus worker stopped", "workerId", id)
			return
		case wrapper := <-bus.eventQueue:
			bus.processEvent(wrapper.ctx, wrapper.event)
		}
	}
}

// processEvent 处理单个事件
func (bus *EventBus) processEvent(ctx context.Context, event model.DomainEvent) {
	bus.mutex.RLock()
	handlers := bus.handlers[event.Type]
	globalHandlers := bus.globalHandlers
	bus.mutex.RUnlock()

	// 执行类型特定的处理器
	for _, handler := range handlers {
		bus.safeExecuteHandler(ctx, event, handler)
	}

	// 执行全局处理器
	for _, handler := range globalHandlers {
		bus.safeExecuteHandler(ctx, event, handler)
	}
}

// safeExecuteHandler 安全执行处理器（带 panic 恢复）
func (bus *EventBus) safeExecuteHandler(ctx context.Context, event model.DomainEvent, handler EventHandler) {
	defer func() {
		if r := recover(); r != nil {
			bus.logger.Error("event handler panic",
				"eventType", event.Type,
				"error", r,
			)
		}
	}()

	handler(ctx, event)
}

// Subscribe 订阅特定类型的事件
func (bus *EventBus) Subscribe(eventType model.DomainEventType, handler EventHandler) {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	bus.handlers[eventType] = append(bus.handlers[eventType], handler)
	bus.logger.Debug("event handler registered", "eventType", eventType)
}

// SubscribeAll 订阅所有事件
func (bus *EventBus) SubscribeAll(handler EventHandler) {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	bus.globalHandlers = append(bus.globalHandlers, handler)
	bus.logger.Debug("global event handler registered")
}

// SubscribeMultiple 订阅多种类型的事件
func (bus *EventBus) SubscribeMultiple(eventTypes []model.DomainEventType, handler EventHandler) {
	for _, eventType := range eventTypes {
		bus.Subscribe(eventType, handler)
	}
}

// Publish 发布事件（异步）
func (bus *EventBus) Publish(ctx context.Context, event model.DomainEvent) {
	select {
	case bus.eventQueue <- eventWrapper{ctx: ctx, event: event}:
		bus.logger.Debug("event published", "eventType", event.Type)
	default:
		bus.logger.Warn("event queue full, dropping event", "eventType", event.Type)
	}
}

// PublishSync 同步发布事件（阻塞直到处理完成）
func (bus *EventBus) PublishSync(ctx context.Context, event model.DomainEvent) {
	bus.processEvent(ctx, event)
}

// Stop 停止事件总线
func (bus *EventBus) Stop() {
	bus.logger.Info("stopping event bus")
	bus.cancel()
	bus.wg.Wait()
	close(bus.eventQueue)
	bus.logger.Info("event bus stopped")
}

// QueueSize 返回当前队列中的事件数量
func (bus *EventBus) QueueSize() int {
	return len(bus.eventQueue)
}

// HandlerCount 返回注册的处理器数量
func (bus *EventBus) HandlerCount() int {
	bus.mutex.RLock()
	defer bus.mutex.RUnlock()

	count := len(bus.globalHandlers)
	for _, handlers := range bus.handlers {
		count += len(handlers)
	}
	return count
}
