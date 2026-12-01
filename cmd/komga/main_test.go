package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type managedAppStub struct {
	started     chan struct{}
	serveResult chan error
	stopErr     error
	mu          sync.Mutex
	order       []string
}

func (a *managedAppStub) Run() error {
	close(a.started)
	return <-a.serveResult
}
func (a *managedAppStub) Started() <-chan struct{} { return a.started }
func (a *managedAppStub) Stop(context.Context) error {
	a.mu.Lock()
	a.order = append(a.order, "stop")
	a.mu.Unlock()
	a.serveResult <- nil
	return a.stopErr
}

func TestServeApplicationStopsBeforeClosingDatabase(t *testing.T) {
	application := &managedAppStub{started: make(chan struct{}), serveResult: make(chan error, 1)}
	signalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serveApplication(signalCtx, application, func() {
			application.mu.Lock()
			application.order = append(application.order, "close database")
			application.mu.Unlock()
		})
	}()
	select {
	case <-application.started:
	case <-time.After(time.Second):
		t.Fatal("app did not start")
	}
	cancel()
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish")
	}
	application.mu.Lock()
	require.Equal(t, []string{"stop", "close database"}, application.order)
	application.mu.Unlock()
}

func TestServeApplicationErrorStillStopsBeforeDatabaseClose(t *testing.T) {
	application := &managedAppStub{started: make(chan struct{}), serveResult: make(chan error, 1)}
	serveFailure := errors.New("serve failed")
	application.serveResult <- serveFailure
	var order []string
	err := serveApplication(context.Background(), application, func() { order = append(order, "close database") })
	require.ErrorIs(t, err, serveFailure)
	application.mu.Lock()
	require.Equal(t, []string{"stop"}, application.order)
	application.mu.Unlock()
	require.Equal(t, []string{"close database"}, order)
}

func TestServeApplicationDrainErrorKeepsDatabaseOpen(t *testing.T) {
	application := &managedAppStub{
		started: make(chan struct{}), serveResult: make(chan error, 1),
		stopErr: errors.New("task pool drain timed out"),
	}
	signalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	closed := false
	result := make(chan error, 1)
	go func() {
		result <- serveApplication(signalCtx, application, func() { closed = true })
	}()
	select {
	case <-application.started:
	case <-time.After(time.Second):
		t.Fatal("app did not start")
	}
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, application.stopErr)
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish")
	}
	require.False(t, closed)
}
