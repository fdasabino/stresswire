// Package banking serves the synthetic bank and account application shared by
// the local demo and the standalone resilience example.
package banking

import (
	"io"
	"net/http"

	"github.com/fdasabino/stresswire/internal/proxy"
)

func Application(client *http.Client, target string) *http.ServeMux {
	appHandler := http.NewServeMux()

	appHandler.HandleFunc("GET /snapshot", snapshot(client, target, true))
	// Negative control for the recipe suite. Only this route drops the capability.
	appHandler.HandleFunc("GET /unscoped", snapshot(client, target, false))
	return appHandler
}

func Bank() http.Handler {
	bank := http.NewServeMux()
	bank.HandleFunc("GET /balance", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(proxy.ContextHeader) != "" {
			http.Error(w, "unexpected test context at dependency", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"balance":42}`)
	})
	return bank
}
