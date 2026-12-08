package idempotency

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type memoryStore struct {
	mu      sync.Mutex
	records map[string]memoryRecord
}

type memoryRecord struct {
	requestHash string
	response    *CachedResponse
}

func newMemoryStore() *memoryStore {
	return &memoryStore{records: make(map[string]memoryRecord)}
}

func (s *memoryStore) Claim(_ context.Context, tokenHash, requestHash string) (*CachedResponse, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.records[tokenHash]
	if !exists {
		s.records[tokenHash] = memoryRecord{requestHash: requestHash}
		return nil, true, nil
	}
	if record.requestHash != requestHash {
		return nil, false, ErrKeyReuse
	}
	if record.response == nil {
		return nil, false, ErrInProgress
	}
	response := *record.response
	response.Body = bytes.Clone(record.response.Body)
	return &response, false, nil
}

func (s *memoryStore) Complete(_ context.Context, tokenHash, requestHash string, response CachedResponse) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.records[tokenHash]
	if !exists || record.requestHash != requestHash || record.response != nil {
		return errors.New("reservation not found")
	}
	response.Body = bytes.Clone(response.Body)
	record.response = &response
	s.records[tokenHash] = record
	return nil
}

func idempotencyTestRouter(store Store, calls *atomic.Int32) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/salas", Middleware(store), func(c *gin.Context) {
		calls.Add(1)
		c.Data(http.StatusCreated, "application/json", []byte(`{"name":"estudio"}`))
	})
	return router
}

func idempotencyTestRequest(router http.Handler, key, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/salas", bytes.NewBufferString(body))
	if key != "" {
		request.Header.Set(headerName, key)
	}
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestMiddlewareReplaysCompletedResponse(t *testing.T) {
	var calls atomic.Int32
	router := idempotencyTestRouter(newMemoryStore(), &calls)

	first := idempotencyTestRequest(router, "token-1", `{"name":"estudio"}`)
	second := idempotencyTestRequest(router, "token-1", `{"name":"estudio"}`)
	if first.Code != http.StatusCreated || second.Code != first.Code {
		t.Fatalf("statuses = %d, %d; want %d for both", first.Code, second.Code, http.StatusCreated)
	}
	if first.Body.String() != second.Body.String() {
		t.Fatalf("response bodies differ: %q != %q", first.Body.String(), second.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}
}

func TestMiddlewareRejectsKeyReusedWithDifferentRequest(t *testing.T) {
	var calls atomic.Int32
	router := idempotencyTestRouter(newMemoryStore(), &calls)

	first := idempotencyTestRequest(router, "token-1", `{"name":"estudio"}`)
	second := idempotencyTestRequest(router, "token-1", `{"name":"trabajo"}`)
	if first.Code != http.StatusCreated || second.Code != http.StatusConflict {
		t.Fatalf("statuses = %d, %d; want %d, %d", first.Code, second.Code, http.StatusCreated, http.StatusConflict)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}
}

func TestMiddlewareRequiresIdempotencyKey(t *testing.T) {
	var calls atomic.Int32
	router := idempotencyTestRouter(newMemoryStore(), &calls)

	response := idempotencyTestRequest(router, "", `{"name":"estudio"}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if calls.Load() != 0 {
		t.Fatalf("handler calls = %d, want 0", calls.Load())
	}
}

func TestMiddlewareRejectsConcurrentDuplicate(t *testing.T) {
	var calls atomic.Int32
	store := newMemoryStore()
	router := gin.New()
	started := make(chan struct{})
	release := make(chan struct{})
	router.POST("/api/salas", Middleware(store), func(c *gin.Context) {
		calls.Add(1)
		close(started)
		<-release
		c.Data(http.StatusCreated, "application/json", []byte(`{"name":"estudio"}`))
	})

	firstRequest := httptest.NewRequest(http.MethodPost, "/api/salas", bytes.NewBufferString(`{"name":"estudio"}`))
	firstRequest.Header.Set(headerName, "token-1")
	firstResponse := httptest.NewRecorder()
	firstDone := make(chan struct{})
	go func() {
		router.ServeHTTP(firstResponse, firstRequest)
		close(firstDone)
	}()
	<-started

	second := idempotencyTestRequest(router, "token-1", `{"name":"estudio"}`)
	if second.Code != http.StatusConflict {
		t.Fatalf("concurrent status = %d, want %d", second.Code, http.StatusConflict)
	}
	close(release)
	<-firstDone

	if firstResponse.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d", firstResponse.Code, http.StatusCreated)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}
}

func TestRedisStoreReplaysCompletedResponse(t *testing.T) {
	rawURL := os.Getenv("IDEMPOTENCY_TEST_REDIS_URL")
	if rawURL == "" {
		t.Skip("set IDEMPOTENCY_TEST_REDIS_URL to run the Redis integration test")
	}
	ctx := context.Background()
	scope := "test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	store, err := NewRedisStore(ctx, rawURL, scope)
	if err != nil {
		t.Fatalf("create Redis store: %v", err)
	}
	defer store.Close()

	var calls atomic.Int32
	router := idempotencyTestRouter(store, &calls)
	first := idempotencyTestRequest(router, "redis-token", `{"name":"estudio"}`)
	second := idempotencyTestRequest(router, "redis-token", `{"name":"estudio"}`)
	if first.Code != http.StatusCreated || second.Code != first.Code {
		t.Fatalf("statuses = %d, %d; want %d for both", first.Code, second.Code, http.StatusCreated)
	}
	if first.Body.String() != second.Body.String() {
		t.Fatalf("response bodies differ: %q != %q", first.Body.String(), second.Body.String())
	}
	differentRequest := idempotencyTestRequest(router, "redis-token", `{"name":"trabajo"}`)
	if differentRequest.Code != http.StatusConflict {
		t.Fatalf("reused key status = %d, want %d", differentRequest.Code, http.StatusConflict)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}

	tokenHash := hash("redis-in-progress-token")
	requestHash := hash("redis-in-progress-request")
	if _, claimed, err := store.Claim(ctx, tokenHash, requestHash); err != nil || !claimed {
		t.Fatalf("initial Redis claim = %v, %v; want acquired", claimed, err)
	}
	if _, claimed, err := store.Claim(ctx, tokenHash, requestHash); !errors.Is(err, ErrInProgress) || claimed {
		t.Fatalf("duplicate Redis claim = %v, %v; want in-progress conflict", claimed, err)
	}
}
