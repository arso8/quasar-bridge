package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUnavailableModelIsDistinguishedFromBadRequest(t *testing.T) {
	for status, want := range map[int][2]bool{
		http.StatusTooManyRequests: {true, true}, http.StatusBadGateway: {true, false},
		http.StatusUnauthorized: {true, false}, http.StatusBadRequest: {false, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		_, err := (&Client{BaseURL: server.URL}).Complete(t.Context(), []Message{{Role: "user", Content: "?"}}, false)
		server.Close()
		unavailable, limited := Unavailable(err)
		if err == nil || [2]bool{unavailable, limited} != want {
			t.Errorf("HTTP %d: unavailable=%v limited=%v err=%v", status, unavailable, limited, err)
		}
		if failure, ok := errors.AsType[*HTTPError](err); !ok || failure.StatusCode != status {
			t.Errorf("HTTP %d: provider details lost", status)
		}
	}
	if unavailable, _ := Unavailable(unavailableUnlessCanceled(context.Canceled)); unavailable {
		t.Error("an interrupted request marked the model as unavailable")
	}
}

func TestExhaustedCreditsAreNotABadRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API. Please go to Plans & Billing to upgrade or purchase credits."}}`))
	}))
	defer server.Close()
	_, err := (&Client{BaseURL: server.URL}).Complete(t.Context(), []Message{{Role: "user", Content: "?"}}, false)
	if unavailable, limited := Unavailable(err); !unavailable || !limited || requests != 1 {
		t.Errorf("unavailable=%v limited=%v requests=%d err=%v", unavailable, limited, requests, err)
	}
}
