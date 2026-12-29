package finalize

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunTimesOutHangingCommand(t *testing.T) {
	f := &Finalizer{CmdTimeout: 100 * time.Millisecond}
	err := f.run(context.Background(), nil, "sleep", "5")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}
