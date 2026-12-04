package main

import (
	"net/http"
	"testing"

	"github.com/board-uai/clocess/config"
)

func TestServerTimeouts(t *testing.T) {
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(":0", http.NotFoundHandler(), cfg)
	if srv.ReadHeaderTimeout <= 0 {
		t.Fatal("ReadHeaderTimeout must be set, otherwise slow headers hold connections forever")
	}
	if srv.IdleTimeout <= 0 {
		t.Fatal("IdleTimeout must be set")
	}
	if srv.ReadTimeout != 0 || srv.WriteTimeout != 0 {
		t.Fatal("whole-request timeouts would cut large uploads and downloads")
	}
}
