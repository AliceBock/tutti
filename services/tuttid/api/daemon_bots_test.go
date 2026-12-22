package api

import (
	"net/http"
	"testing"
)

func TestBotCatalogReportsUnavailableWithoutAStore(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewRoutes(DaemonAPI{}))
	response := performGeneratedRouteRequest(t, mux, http.MethodGet, "/v1/bots", nil)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("bot catalog route status = %d, expected explicit unavailable response without a store", response.Code)
	}
}

func TestBotTriggerDeletionHasAWorkspaceScopedRoute(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewRoutes(DaemonAPI{}))
	response := performGeneratedRouteRequest(t, mux, http.MethodDelete, "/v1/workspaces/example/bots/reviewer/triggers/rule", nil)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("delete Bot trigger route status = %d, expected service unavailable", response.Code)
	}
}
