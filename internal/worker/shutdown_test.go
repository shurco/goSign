package worker

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
)

// stuckWorker holds a Status call open until the server cancels it.
type stuckWorker struct {
	workerv1.UnimplementedWorkerServiceServer

	entered chan struct{}
}

func (s stuckWorker) Status(ctx context.Context, _ *workerv1.StatusRequest) (*workerv1.StatusResponse, error) {
	close(s.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestStopGRPC_CutsOffStuckCall(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	stuck := stuckWorker{entered: make(chan struct{})}
	workerv1.RegisterWorkerServiceServer(srv, stuck)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	go func() {
		_, _ = workerv1.NewWorkerServiceClient(conn).Status(t.Context(), &workerv1.StatusRequest{})
	}()
	<-stuck.entered

	stopped := make(chan struct{})
	go func() {
		stopGRPC(srv, 100*time.Millisecond)
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stopGRPC still waits for the stuck call")
	}
}
