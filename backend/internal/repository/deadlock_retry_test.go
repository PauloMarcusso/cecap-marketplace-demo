package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryOnDeadlock(t *testing.T) {
	deadlock := &pgconn.PgError{Code: "40P01"}
	ctx := context.Background()

	calls := 0
	err := retryOnDeadlock(ctx, 3, func() error {
		calls++
		if calls < 3 {
			return deadlock
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("deadlock deveria ser repetido até passar: err=%v calls=%d", err, calls)
	}

	calls = 0
	err = retryOnDeadlock(ctx, 3, func() error { calls++; return deadlock })
	if !errors.Is(err, deadlock) || calls != 3 {
		t.Fatalf("deve parar em 3 tentativas: err=%v calls=%d", err, calls)
	}

	calls = 0
	other := errors.New("outro erro")
	err = retryOnDeadlock(ctx, 3, func() error { calls++; return other })
	if !errors.Is(err, other) || calls != 1 {
		t.Fatalf("outro erro não é repetido: err=%v calls=%d", err, calls)
	}

	calls = 0
	err = retryOnDeadlock(ctx, 3, func() error {
		calls++
		if calls < 3 {
			return errRelock
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("errRelock deveria ser repetido até passar: err=%v calls=%d", err, calls)
	}

	calls = 0
	err = retryOnDeadlock(ctx, 3, func() error { calls++; return errRelock })
	if !errors.Is(err, errRelock) || calls != 3 || !strings.Contains(err.Error(), "junção") {
		t.Fatalf("errRelock deve parar em 3 tentativas com contexto: err=%v calls=%d", err, calls)
	}
}
