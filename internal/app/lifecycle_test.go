package app

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/scheduler"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler"
	"github.com/stretchr/testify/require"
)

type lifecycleTaskRepo struct {
	repository.TaskRepository
	claims atomic.Int64
}

type uncooperativeTaskRepo struct {
	repository.TaskRepository
	claimed  atomic.Bool
	releases atomic.Int64
}

func (r *uncooperativeTaskRepo) ClaimPending(_ context.Context, owner string, _ int) ([]*model.Task, error) {
	if r.claimed.Swap(true) {
		return nil, nil
	}
	return []*model.Task{{ID: "uncooperative", OwnerID: owner, LeaseGeneration: 1, Status: model.TaskStatusRunning}}, nil
}
func (r *uncooperativeTaskRepo) RecoverStale(context.Context, time.Duration) (int64, error) {
	return 0, nil
}
func (r *uncooperativeTaskRepo) HeartbeatLeases(_ context.Context, leases []model.TaskLease) ([]model.TaskLease, error) {
	return leases, nil
}
func (r *uncooperativeTaskRepo) ReleaseLeased(context.Context, model.TaskLease) (bool, error) {
	r.releases.Add(1)
	return true, nil
}

func (r *lifecycleTaskRepo) ClaimPending(context.Context, string, int) ([]*model.Task, error) {
	r.claims.Add(1)
	return nil, nil
}
func (r *lifecycleTaskRepo) RecoverStale(context.Context, time.Duration) (int64, error) {
	return 0, nil
}

func TestAppStopWakesSSEAndClosesHTTPListener(t *testing.T) {
	gin.SetMode(gin.TestMode)
	application := NewApp(nil, nil)
	application.Router = gin.New()
	application.SSEBroker = sse.NewBroker()
	statusStarted, statusStopped := make(chan struct{}), make(chan struct{})
	application.taskStatusRun = func(ctx context.Context) {
		close(statusStarted)
		<-ctx.Done()
		close(statusStopped)
	}
	application.Router.GET("/events", handler.NewSSEHandler(application.SSEBroker).Stream)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	serveResult := make(chan error, 1)
	go func() { serveResult <- application.Serve(listener) }()
	select {
	case <-application.Started():
	case <-time.After(time.Second):
		t.Fatal("app did not start")
	}
	select {
	case <-statusStarted:
	case <-time.After(time.Second):
		t.Fatal("task status loop did not start")
	}

	client := &http.Client{Timeout: time.Second}
	response, err := client.Get("http://" + listener.Addr().String() + "/events")
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	line, err := bufio.NewReader(response.Body).ReadString('\n')
	require.NoError(t, err)
	require.Contains(t, line, "event: connected")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, application.Stop(ctx))
	select {
	case <-statusStopped:
	default:
		t.Fatal("task status loop remained active after stop")
	}
	require.NoError(t, <-serveResult)
	require.Equal(t, 0, application.SSEBroker.ClientCount())
	_, err = client.Get("http://" + listener.Addr().String() + "/events")
	require.Error(t, err)
	require.NoError(t, application.Stop(ctx))
}

func TestAppStopClosesClaimGateBeforeWaitingForHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	application := NewApp(nil, nil)
	application.Router = gin.New()
	repo := &lifecycleTaskRepo{}
	application.TaskPool = task.NewPool(1, 5*time.Millisecond, repo, task.TaskHandlerFunc(func(context.Context, *model.Task) error {
		t.Fatal("unclaimed task executed")
		return nil
	}))
	application.TrashCleanupScheduler = scheduler.NewTrashCleanupScheduler(nil, repo, 4)
	application.EventBus = events.NewEventBus(nil)
	httpStarted, releaseHTTP := make(chan struct{}), make(chan struct{})
	application.Router.GET("/hold", func(c *gin.Context) {
		close(httpStarted)
		<-releaseHTTP
		c.Status(http.StatusOK)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	serveResult := make(chan error, 1)
	go func() { serveResult <- application.Serve(listener) }()
	select {
	case <-application.Started():
	case <-time.After(time.Second):
		t.Fatal("app did not start")
	}
	responseResult := make(chan error, 1)
	go func() {
		response, getErr := http.Get("http://" + listener.Addr().String() + "/hold")
		if getErr == nil {
			_ = response.Body.Close()
		}
		responseResult <- getErr
	}()
	select {
	case <-httpStarted:
	case <-time.After(time.Second):
		t.Fatal("HTTP handler did not start")
	}
	deadline := time.After(time.Second)
	for repo.claims.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("pool did not poll")
		case <-time.After(time.Millisecond):
		}
	}
	stopResult := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		stopResult <- application.Stop(ctx)
	}()
	for {
		application.lifecycleMu.Lock()
		stopping := application.stopping
		application.lifecycleMu.Unlock()
		if stopping {
			break
		}
		select {
		case <-deadline:
			t.Fatal("stop did not begin")
		case <-time.After(time.Millisecond):
		}
	}
	time.Sleep(20 * time.Millisecond)
	claimCount := repo.claims.Load()
	time.Sleep(30 * time.Millisecond)
	require.Equal(t, claimCount, repo.claims.Load())
	close(releaseHTTP)
	require.NoError(t, <-responseResult)
	require.NoError(t, <-stopResult)
	require.NoError(t, <-serveResult)
}

func TestAppCannotServeAfterStop(t *testing.T) {
	application := NewApp(nil, nil)
	application.Router = gin.New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, application.Stop(ctx))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.Error(t, application.Serve(listener))
	select {
	case <-application.Started():
		t.Fatal("stopped app became started")
	default:
	}
}

func TestAppStopTimeoutKeepsResourcesForUncooperativeHandler(t *testing.T) {
	application := NewApp(nil, nil)
	application.Router = gin.New()
	repo := &uncooperativeTaskRepo{}
	bus := events.NewEventBus(nil)
	application.EventBus = bus
	eventDelivered := make(chan struct{}, 1)
	bus.Subscribe(model.DomainEventBookUpdated, func(context.Context, model.DomainEvent) {
		eventDelivered <- struct{}{}
	})
	handlerStarted, releaseHandler := make(chan struct{}), make(chan struct{})
	application.TaskPool = task.NewPool(1, 5*time.Millisecond, repo, task.TaskHandlerFunc(func(context.Context, *model.Task) error {
		close(handlerStarted)
		<-releaseHandler
		bus.Publish(context.Background(), model.DomainEvent{Type: model.DomainEventBookUpdated})
		return nil
	}))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	serveResult := make(chan error, 1)
	go func() { serveResult <- application.Serve(listener) }()
	select {
	case <-handlerStarted:
	case <-time.After(time.Second):
		t.Fatal("task did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	require.Error(t, application.Stop(ctx))
	require.Equal(t, 1, application.TaskPool.RunningCount())
	require.Zero(t, repo.releases.Load())
	close(releaseHandler)
	select {
	case <-eventDelivered:
	case <-time.After(time.Second):
		t.Fatal("shared event bus stopped while handler was still running")
	}
	require.Eventually(t, func() bool { return application.TaskPool.RunningCount() == 0 }, time.Second, time.Millisecond)
	require.EqualValues(t, 1, repo.releases.Load())
	require.NoError(t, <-serveResult)
	bus.Stop()
}
