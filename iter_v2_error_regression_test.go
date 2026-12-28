package stripe

import (
	"context"
	"errors"
	"testing"
)

func TestV2ListNilPagePreservesFetchError(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Errorf("unexpected panic: %v", recovered)
		}
	}()

	wantErr := errors.New("fetch failed")
	calls, yieldedErrors, yieldedItems := 0, 0, 0
	list := newV2List(context.Background(), "/test", nil, func(context.Context, string, ParamsContainer) (*V2Page[string], error) {
		calls++
		return nil, wantErr
	})
	list.All(context.Background())(func(_ string, err error) bool {
		if errors.Is(err, wantErr) {
			yieldedErrors++
		} else {
			yieldedItems++
		}
		return true
	})
	if calls != 1 || yieldedErrors != 1 || yieldedItems != 0 || !errors.Is(list.Err(), wantErr) {
		t.Fatalf("calls=%d errors=%d items=%d Err=%v", calls, yieldedErrors, yieldedItems, list.Err())
	}
}

func TestV2ListNilPageWithoutError(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Errorf("unexpected panic: %v", recovered)
		}
	}()

	list := newV2List(context.Background(), "/test", nil, func(context.Context, string, ParamsContainer) (*V2Page[string], error) {
		return nil, nil
	})
	if list.Err() == nil {
		t.Fatal("nil page must return an error")
	}
	if len(list.Data()) != 0 {
		t.Fatal("nil page must contain no items")
	}
}

func TestV2ListStopsAfterErrorEvenWithNextPage(t *testing.T) {
	wantErr := errors.New("fetch failed")
	calls, yieldedErrors, yieldedItems := 0, 0, 0
	list := newV2List(context.Background(), "/test", nil, func(context.Context, string, ParamsContainer) (*V2Page[string], error) {
		calls++
		if calls == 1 {
			return &V2Page[string]{Data: []string{"partial"}, V2ListMeta: V2ListMeta{NextPageURL: "/test?page=2"}}, wantErr
		}
		return &V2Page[string]{Data: []string{"unexpected"}}, nil
	})
	list.All(context.Background())(func(_ string, err error) bool {
		if errors.Is(err, wantErr) {
			yieldedErrors++
		} else {
			yieldedItems++
		}
		return true
	})
	t.Logf("fetches=%d errors=%d items=%d", calls, yieldedErrors, yieldedItems)
	if calls != 1 || yieldedErrors != 1 || yieldedItems != 1 {
		t.Fatalf("expected 1 fetch, 1 error and 1 partial item, got %d, %d, %d", calls, yieldedErrors, yieldedItems)
	}
}
