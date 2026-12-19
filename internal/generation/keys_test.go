package generation

import (
	"context"
	"image2ai/internal/domain"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// TestGenerateUsesKeysInOrderAndFallsBackOnRejection covers the aggregation
// contract: the first usable key is used, a rejected key is skipped for the
// next one, and the key that worked becomes the starting point.
func TestGenerateUsesKeysInOrderAndFallsBackOnRejection(t *testing.T) {
	var mu sync.Mutex
	seen := []string{}
	service, store, _ := setupService(t, func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Lock()
		seen = append(seen, key)
		mu.Unlock()
		if key == "first-key" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"message":"invalid key"}}`))
			return
		}
		sendPNG(w)
	})
	store.config.Providers[0].APIKey = "first-key"
	store.config.Providers[0].Keys = []domain.ProviderKey{{Name: "主号", Key: "first-key"}, {Name: "备用", Key: "second-key"}}

	if _, err := service.Generate(context.Background(), baseArgs(), nil); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != "first-key" || seen[1] != "second-key" {
		t.Fatalf("keys must be tried in order: %v", seen)
	}

	if _, err := service.Generate(context.Background(), baseArgs(), nil); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 || seen[2] != "second-key" {
		t.Fatalf("a working key must become the starting point: %v", seen)
	}
}

func TestGenerateWithoutWorkingKeyReportsFailure(t *testing.T) {
	seen := []string{}
	service, store, _ := setupService(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":{"message":"quota exhausted"}}`))
	})
	store.config.Providers[0].Keys = []domain.ProviderKey{{Key: "one"}, {Key: "two"}}
	if _, err := service.Generate(context.Background(), baseArgs(), nil); err == nil {
		t.Fatal("generation must fail when every key fails")
	}
	if len(seen) != 2 || seen[0] != "one" || seen[1] != "two" {
		t.Fatalf("all keys must be tried once: %v", seen)
	}
}

func TestGenerateDoesNotSwitchKeysForRequestErrors(t *testing.T) {
	seen := []string{}
	service, store, _ := setupService(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"bad size"}}`))
	})
	store.config.Providers[0].Keys = []domain.ProviderKey{{Key: "one"}, {Key: "two"}}
	if _, err := service.Generate(context.Background(), baseArgs(), nil); err == nil {
		t.Fatal("a bad request must fail")
	}
	if len(seen) != 1 || seen[0] != "one" {
		t.Fatalf("a request error must not be retried with another key: %v", seen)
	}
}

func TestPlanNamesTheFirstKey(t *testing.T) {
	service, store, _ := setupService(t, func(w http.ResponseWriter, r *http.Request) {})
	store.config.Providers[0].APIKey = ""
	store.config.Providers[0].Keys = []domain.ProviderKey{{Name: "主号", Key: "sk-123456"}, {Name: "备用", Key: "sk-654321"}}
	plan, err := service.Plan(baseArgs())
	if err != nil {
		t.Fatal(err)
	}
	if plan.APIKey != "****3456" || plan.APIKeyName != "主号" {
		t.Fatalf("plan must show the first key and its name: %+v", plan)
	}
}

func TestNormalizeProviderKeys(t *testing.T) {
	providers, err := NormalizeProviders([]domain.Provider{{
		ID: "local", BaseURL: "https://example.test/v1", Models: []string{"image"},
		APIKey: "legacy",
		Keys: []domain.ProviderKey{
			{Name: " 主号 ", Key: " k1 "},
			{Name: "", Key: "k1"},
			{},
			{Name: "备用", Key: "k2"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	keys := providers[0].Keys
	if len(keys) != 2 || keys[0].Name != "主号" || keys[0].Key != "k1" || keys[1].Name != "备用" || keys[1].Key != "k2" {
		t.Fatalf("keys not normalized: %+v", keys)
	}
	if providers[0].APIKey != "k1" {
		t.Fatalf("the legacy field must mirror the first key: %q", providers[0].APIKey)
	}
	if _, err := NormalizeProviders([]domain.Provider{{ID: "local", BaseURL: "http://127.0.0.1", Models: []string{"image"}, Keys: make([]domain.ProviderKey, domain.MaxProviderKeys+1)}}); err == nil {
		t.Fatal("too many keys must be refused")
	}
}
