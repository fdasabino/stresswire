package banking

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/fdasabino/stresswire/internal/proxy"
)

type snapshotResponse struct {
	Mode       string `json:"mode"`
	Balance    int    `json:"balance"`
	Reason     string `json:"reason,omitempty"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

// The snapshot endpoint makes one bounded attempt and serves a cached balance
// on failure. Only the synthetic bank's integer Retry-After format is supported.
func snapshot(client *http.Client, target string, propagate bool) http.HandlerFunc {
	return func(w http.ResponseWriter, incoming *http.Request) {
		ctx, cancel := context.WithTimeout(incoming.Context(), 300*time.Millisecond)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			http.Error(w, "invalid bank route", http.StatusInternalServerError)
			return
		}
		if values := incoming.Header.Values(proxy.ContextHeader); propagate && len(values) == 1 {
			request.Header.Set(proxy.ContextHeader, values[0])
		}
		result := fetchSnapshot(client, request)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

func fetchSnapshot(client *http.Client, request *http.Request) snapshotResponse {
	cached := snapshotResponse{Mode: "fallback", Balance: 40, Reason: "bank_error"}
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			cached.Reason = "deadline"
		}
		return cached
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		var bank struct{ Balance *int }
		if err := json.NewDecoder(io.LimitReader(response.Body, 1024)).Decode(&bank); err == nil && bank.Balance != nil {
			return snapshotResponse{Mode: "live", Balance: *bank.Balance}
		}
	case http.StatusServiceUnavailable:
		cached.Reason = "unavailable"
	case http.StatusTooManyRequests:
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 && seconds <= 86400 {
			cached.Reason, cached.RetryAfter = "rate_limited", seconds
		}
	}
	return cached
}
