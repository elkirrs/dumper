package runner

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunWithCtx(t *testing.T) {
	t.Run("Function completes successfully", func(t *testing.T) {
		ctx := context.Background()
		err := RunWithCtx(ctx, func() error {
			time.Sleep(10 * time.Millisecond)
			return nil
		})
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	})

	t.Run("Function returns error", func(t *testing.T) {
		ctx := context.Background()
		expected := errors.New("something went wrong")
		err := RunWithCtx(ctx, func() error {
			return expected
		})
		if !errors.Is(err, expected) {
			t.Fatalf("expected %v, got %v", expected, err)
		}
	})

	t.Run("Context canceled before function finishes", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		finished := make(chan struct{})

		err := RunWithCtx(ctx, func() error {
			defer close(finished)
			time.Sleep(200 * time.Millisecond)
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context deadline exceeded, got %v", err)
		}
		select {
		case <-finished:
		default:
			t.Fatal("runner returned before the operation finished")
		}
	})

	t.Run("Context already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		started := false

		err := RunWithCtx(ctx, func() error {
			started = true
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context canceled, got %v", err)
		}
		if started {
			t.Fatal("operation ran with an already canceled context")
		}
	})

	t.Run("Function finishes before context cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		err := RunWithCtx(ctx, func() error {
			time.Sleep(20 * time.Millisecond)
			return nil
		})
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	})
}
