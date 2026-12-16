package main

import "net/http"

func newHealthMux() *http.ServeMux {
	mux := http.NewServeMux()
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Bot is alive!"))
	}
	mux.HandleFunc("/", healthHandler)
	mux.HandleFunc("/health", healthHandler)
	return mux
}
