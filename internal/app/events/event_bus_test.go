package events

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestNewEventBus(t *testing.T) {
	bus := NewEventBus(nil)
	defer bus.Stop()

	if bus == nil {
		t.Fatal("expected non-nil event bus")
	}
}

func TestEventBus_Subscribe(t *testing.T) {
	bus := NewEventBus(nil)
	defer bus.Stop()

	bus.Subscribe(model.DomainEventLibraryAdded, func(ctx context.Context, event model.DomainEvent) {
		_ = event
	})

	if bus.HandlerCount() != 1 {
		t.Errorf("expected 1 handler, got %d", bus.HandlerCount())
	}
}

func TestEventBus_SubscribeAll(t *testing.T) {
	bus := NewEventBus(nil)
	defer bus.Stop()

	bus.SubscribeAll(func(ctx context.Context, event model.DomainEvent) {
		_ = event
	})

	if bus.HandlerCount() != 1 {
		t.Errorf("expected 1 global handler, got %d", bus.HandlerCount())
	}
}

func TestEventBus_SubscribeMultiple(t *testing.T) {
	bus := NewEventBus(nil)
	defer bus.Stop()

	eventTypes := []model.DomainEventType{
		model.DomainEventLibraryAdded,
		model.DomainEventSeriesAdded,
		model.DomainEventBookAdded,
	}

	bus.SubscribeMultiple(eventTypes, func(ctx context.Context, event model.DomainEvent) {
		_ = event
	})

	if bus.HandlerCount() != 3 {
		t.Errorf("expected 3 handlers, got %d", bus.HandlerCount())
	}
}

func TestEventBus_Publish(t *testing.T) {
	bus := NewEventBus(&EventBusConfig{
		WorkerPoolSize: 2,
		QueueSize:      100,
	})
	defer bus.Stop()

	var counter int32
	var wg sync.WaitGroup
	wg.Add(1)

	bus.Subscribe(model.DomainEventLibraryAdded, func(ctx context.Context, event model.DomainEvent) {
		atomic.AddInt32(&counter, 1)
		wg.Done()
	})

	event := model.NewDomainEvent(model.DomainEventLibraryAdded, map[string]interface{}{
		"libraryId": "test-lib-id",
	})

	bus.Publish(context.Background(), event)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if atomic.LoadInt32(&counter) != 1 {
			t.Errorf("expected counter to be 1, got %d", counter)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for event handler")
	}
}

func TestEventBus_PublishSync(t *testing.T) {
	bus := NewEventBus(nil)
	defer bus.Stop()

	var counter int32

	bus.Subscribe(model.DomainEventLibraryAdded, func(ctx context.Context, event model.DomainEvent) {
		atomic.AddInt32(&counter, 1)
	})

	event := model.NewDomainEvent(model.DomainEventLibraryAdded, nil)
	bus.PublishSync(context.Background(), event)

	if atomic.LoadInt32(&counter) != 1 {
		t.Errorf("expected counter to be 1, got %d", counter)
	}
}

func TestEventBus_GlobalHandler(t *testing.T) {
	bus := NewEventBus(&EventBusConfig{
		WorkerPoolSize: 1,
		QueueSize:      100,
	})
	defer bus.Stop()

	var counter int32
	var wg sync.WaitGroup
	wg.Add(2)

	// 全局处理器应该接收所有事件
	bus.SubscribeAll(func(ctx context.Context, event model.DomainEvent) {
		atomic.AddInt32(&counter, 1)
		wg.Done()
	})

	bus.Publish(context.Background(), model.NewDomainEvent(model.DomainEventLibraryAdded, nil))
	bus.Publish(context.Background(), model.NewDomainEvent(model.DomainEventSeriesAdded, nil))

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if atomic.LoadInt32(&counter) != 2 {
			t.Errorf("expected counter to be 2, got %d", counter)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for event handlers")
	}
}

func TestEventBus_PanicRecovery(t *testing.T) {
	bus := NewEventBus(&EventBusConfig{
		WorkerPoolSize: 1,
		QueueSize:      100,
	})
	defer bus.Stop()

	var counter int32
	var wg sync.WaitGroup
	wg.Add(2)

	// 第一个处理器会 panic
	bus.Subscribe(model.DomainEventLibraryAdded, func(ctx context.Context, event model.DomainEvent) {
		defer wg.Done()
		panic("test panic")
	})

	// 第二个处理器应该正常执行
	bus.Subscribe(model.DomainEventLibraryAdded, func(ctx context.Context, event model.DomainEvent) {
		defer wg.Done()
		atomic.AddInt32(&counter, 1)
	})

	bus.Publish(context.Background(), model.NewDomainEvent(model.DomainEventLibraryAdded, nil))

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if atomic.LoadInt32(&counter) != 1 {
			t.Errorf("expected counter to be 1, got %d", counter)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for event handlers")
	}
}

func TestEventBus_QueueSize(t *testing.T) {
	bus := NewEventBus(&EventBusConfig{
		WorkerPoolSize: 0, // 使用默认值
		QueueSize:      10,
	})
	defer bus.Stop()

	// 初始队列大小应为 0
	if bus.QueueSize() != 0 {
		t.Errorf("expected queue size to be 0, got %d", bus.QueueSize())
	}
}

func TestEventBus_Stop(t *testing.T) {
	bus := NewEventBus(&EventBusConfig{
		WorkerPoolSize: 2,
		QueueSize:      10,
	})

	// 发布一些事件
	for i := 0; i < 5; i++ {
		bus.Publish(context.Background(), model.NewDomainEvent(model.DomainEventLibraryAdded, nil))
	}

	// 停止应该正常完成
	done := make(chan struct{})
	go func() {
		bus.Stop()
		close(done)
	}()

	select {
	case <-done:
		// 成功
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for event bus to stop")
	}
}

func TestDefaultEventBusConfig(t *testing.T) {
	config := DefaultEventBusConfig()

	if config.WorkerPoolSize != 4 {
		t.Errorf("expected worker pool size 4, got %d", config.WorkerPoolSize)
	}
	if config.QueueSize != 1000 {
		t.Errorf("expected queue size 1000, got %d", config.QueueSize)
	}
	if config.Logger == nil {
		t.Error("expected non-nil logger")
	}
}
