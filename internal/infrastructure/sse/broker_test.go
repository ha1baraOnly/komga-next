package sse

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBrokerStopAndUnregisterConcurrentStreams(t *testing.T) {
	broker := NewBroker()
	const count = 64
	clients := make([]*Client, count)
	for i := range clients {
		clients[i] = &Client{ID: string(rune(i + 1)), Send: make(chan Event, 1)}
		require.True(t, broker.Register(clients[i]))
	}
	var wg sync.WaitGroup
	for _, client := range clients {
		wg.Add(1)
		go func() { defer wg.Done(); broker.Unregister(client) }()
	}
	broker.Stop()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("unregister blocked after broker stop")
	}
	require.Equal(t, 0, broker.ClientCount())
	require.False(t, broker.Register(&Client{ID: "late", Send: make(chan Event, 1)}))
	broker.Broadcast(NewEvent(EventTypeBookAdded, nil))
	broker.Stop()
}

func TestBroker_RunRegisterBroadcastAndUnregister(t *testing.T) {
	broker := NewBroker()
	go broker.Run()
	defer broker.Stop()
	client := &Client{ID: "c1", Send: make(chan Event, 1)}
	require.True(t, broker.Register(client))
	require.Equal(t, 1, broker.ClientCount())
	broker.Broadcast(NewEvent(EventTypeTaskQueue, map[string]interface{}{"count": 1}))
	select {
	case got := <-client.Send:
		require.Equal(t, EventTypeTaskQueue, got.Type)
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for broadcast event")
	}
	broker.Unregister(client)
	require.Equal(t, 0, broker.ClientCount())
}

func TestBroker_BroadcastToUserAndAdmins(t *testing.T) {
	broker := NewBroker()
	userClient := &Client{ID: "u1-main", UserID: "u1", Send: make(chan Event, 1)}
	otherUserClient := &Client{ID: "u2-main", UserID: "u2", Send: make(chan Event, 1)}
	adminClient := &Client{ID: "admin", UserID: "admin", IsAdmin: true, Send: make(chan Event, 1)}
	require.True(t, broker.Register(userClient))
	require.True(t, broker.Register(otherUserClient))
	require.True(t, broker.Register(adminClient))
	defer broker.Stop()

	broker.BroadcastToUser("u1", Event{Type: "USER_ONLY"})
	select {
	case got := <-userClient.Send:
		require.Equal(t, "USER_ONLY", got.Type)
	case <-time.After(time.Second):
		t.Fatal("expected targeted user to receive event")
	}
	select {
	case got := <-otherUserClient.Send:
		t.Fatalf("unexpected event for other user: %#v", got)
	default:
	}

	broker.BroadcastToAdmins(Event{Type: "ADMIN_ONLY"})
	select {
	case got := <-adminClient.Send:
		require.Equal(t, "ADMIN_ONLY", got.Type)
	case <-time.After(time.Second):
		t.Fatal("expected admin to receive event")
	}
	select {
	case got := <-userClient.Send:
		t.Fatalf("unexpected admin event for non-admin: %#v", got)
	default:
	}
	require.Equal(t, 3, broker.ClientCount())
	require.Equal(t, 1, broker.AdminClientCount())
}

func TestBroker_TargetedBroadcastDoesNotBlockOnFullChannel(t *testing.T) {
	broker := NewBroker()
	client := &Client{ID: "c1", UserID: "u1", Send: make(chan Event)}
	require.True(t, broker.Register(client))
	defer broker.Stop()
	done := make(chan struct{})
	go func() { broker.BroadcastToUser("u1", Event{Type: "NO_BLOCK"}); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("BroadcastToUser blocked")
	}
}

func TestFormatEvent(t *testing.T) {
	formatted := FormatEvent(Event{Type: "BookAdded", Data: map[string]interface{}{"id": "b1"}})
	require.True(t, strings.Contains(formatted, "event: BookAdded"))
	require.True(t, strings.Contains(formatted, `"id":"b1"`))
}
