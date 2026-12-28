package event_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	stripe "github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/mock"
)

func TestV2EventListConversionFailure(t *testing.T) {
	for _, badPage := range []int32{1, 2} {
		name := "first_page"
		if badPage == 2 {
			name = "second_page"
		}
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf("unexpected panic after %d HTTP requests: %v", requests.Load(), recovered)
				}
			}()
			server, sc := mock.Server(t, http.MethodGet, "/v2/core/events", &stripe.V2CoreEventListParams{}, func(*stripe.V2CoreEventListParams) []byte {
				n := requests.Add(1)
				if n == badPage {
					return []byte(`{"data":[{"id":"evt_bad","type":"v1.billing.meter.no_meter_found","data":"invalid"}],"next_page_url":null}`)
				}
				return []byte(`{"data":[{"id":"evt_ok","type":"v1.billing.meter.no_meter_found","data":{"developer_message_summary":"ok"}}],"next_page_url":"/v2/core/events?page=2"}`)
			})
			defer server.Close()
			ctx := context.Background()
			items, failures := 0, 0
			list := sc.V2CoreEvents.List(ctx, nil)
			list.All(ctx)(func(_ stripe.V2CoreEvent, err error) bool {
				if err != nil {
					var typeErr *json.UnmarshalTypeError
					if !errors.As(err, &typeErr) {
						t.Errorf("expected conversion error, got %v", err)
					}
					failures++
				} else {
					items++
				}
				return true
			})
			t.Logf("requests=%d items=%d errors=%d", requests.Load(), items, failures)
			if requests.Load() != badPage || items != int(badPage-1) || failures != 1 {
				t.Fatalf("requests=%d items=%d errors=%d", requests.Load(), items, failures)
			}
		})
	}
}
