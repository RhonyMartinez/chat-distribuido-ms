package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	headerName = "Idempotency-Key"
	keyTTL     = 24 * time.Hour
)

var (
	ErrKeyReuse   = errors.New("idempotency key was reused with a different request")
	ErrInProgress = errors.New("request with this idempotency key is in progress")
)

type CachedResponse struct {
	Status      int    `json:"status"`
	ContentType string `json:"contentType"`
	Body        []byte `json:"body"`
}

type redisRecord struct {
	RequestHash string         `json:"requestHash"`
	State       string         `json:"state"`
	Response    CachedResponse `json:"response"`
}

type Store interface {
	Claim(ctx context.Context, tokenHash, requestHash string) (*CachedResponse, bool, error)
	Complete(ctx context.Context, tokenHash, requestHash string, response CachedResponse) error
}

type RedisStore struct {
	client *redis.Client
	scope  string
}

func NewRedisStore(ctx context.Context, rawURL, scope string) (*RedisStore, error) {
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse idempotency Redis URL: %w", err)
	}
	client := redis.NewClient(options)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to idempotency Redis: %w", err)
	}
	return &RedisStore{client: client, scope: scope}, nil
}

func (s *RedisStore) Close() error {
	return s.client.Close()
}

func (s *RedisStore) Claim(ctx context.Context, tokenHash, requestHash string) (*CachedResponse, bool, error) {
	key := s.redisKey(tokenHash)
	result, err := claimScript.Run(ctx, s.client, []string{key}, requestHash, keyTTL.Milliseconds()).Result()
	if err != nil {
		return nil, false, err
	}
	values, ok := result.([]interface{})
	if !ok || len(values) == 0 {
		return nil, false, fmt.Errorf("unexpected idempotency claim response: %T", result)
	}

	switch redisString(values[0]) {
	case "claimed":
		return nil, true, nil
	case "in_progress":
		return nil, false, ErrInProgress
	case "mismatch":
		return nil, false, ErrKeyReuse
	case "completed":
		if len(values) != 2 {
			return nil, false, errors.New("completed idempotency response is missing its payload")
		}
		var record redisRecord
		if err := json.Unmarshal([]byte(redisString(values[1])), &record); err != nil {
			return nil, false, fmt.Errorf("decode cached idempotency response: %w", err)
		}
		return &record.Response, false, nil
	default:
		return nil, false, fmt.Errorf("unknown idempotency claim response: %q", redisString(values[0]))
	}
}

func (s *RedisStore) Complete(ctx context.Context, tokenHash, requestHash string, response CachedResponse) error {
	payload, err := json.Marshal(redisRecord{
		RequestHash: requestHash,
		State:       "completed",
		Response:    response,
	})
	if err != nil {
		return fmt.Errorf("encode idempotency response: %w", err)
	}
	result, err := completeScript.Run(ctx, s.client, []string{s.redisKey(tokenHash)}, requestHash, string(payload), keyTTL.Milliseconds()).Int()
	if err != nil {
		return err
	}
	if result != 1 {
		return errors.New("idempotency reservation expired or changed before completion")
	}
	return nil
}

func (s *RedisStore) redisKey(tokenHash string) string {
	return "unichat:idempotency:" + s.scope + ":" + tokenHash
}

var claimScript = redis.NewScript(`
local existing = redis.call('GET', KEYS[1])
if not existing then
  redis.call('SET', KEYS[1], cjson.encode({requestHash = ARGV[1], state = 'processing'}), 'PX', ARGV[2])
  return {'claimed'}
end
local record = cjson.decode(existing)
if record.requestHash ~= ARGV[1] then
  return {'mismatch'}
end
if record.state == 'completed' then
  return {'completed', existing}
end
return {'in_progress'}
`)

var completeScript = redis.NewScript(`
local existing = redis.call('GET', KEYS[1])
if not existing then
  return 0
end
local record = cjson.decode(existing)
if record.requestHash ~= ARGV[1] or record.state ~= 'processing' then
  return 0
end
redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
return 1
`)

func redisString(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return fmt.Sprint(value)
	}
}

func Middleware(store Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader(headerName))
		if token == "" || len(token) > 255 {
			c.Abort()
			c.JSON(http.StatusBadRequest, gin.H{"error": headerName + " must contain between 1 and 255 characters"})
			return
		}

		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.Abort()
			c.JSON(http.StatusBadRequest, gin.H{"error": "could not read request body"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		requestHash := hash(c.Request.Method + "\n" + c.Request.URL.RequestURI() + "\n" + string(body))
		tokenHash := hash(token)

		cached, claimed, err := store.Claim(c.Request.Context(), tokenHash, requestHash)
		switch {
		case errors.Is(err, ErrKeyReuse):
			c.Abort()
			c.JSON(http.StatusConflict, gin.H{"error": ErrKeyReuse.Error()})
			return
		case errors.Is(err, ErrInProgress):
			c.Abort()
			c.Header("Retry-After", "1")
			c.JSON(http.StatusConflict, gin.H{"error": ErrInProgress.Error()})
			return
		case err != nil:
			c.Abort()
			log.Printf("idempotency claim failed: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "idempotency store unavailable"})
			return
		case cached != nil:
			c.Abort()
			if cached.ContentType != "" {
				c.Header("Content-Type", cached.ContentType)
			}
			c.Status(cached.Status)
			if _, err := c.Writer.Write(cached.Body); err != nil {
				log.Printf("write cached idempotency response failed: %v", err)
			}
			return
		case !claimed:
			c.Abort()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "idempotency store returned an invalid claim"})
			return
		}

		originalWriter := c.Writer
		bufferedWriter := &bufferedResponseWriter{ResponseWriter: originalWriter}
		c.Writer = bufferedWriter
		c.Next()
		c.Writer = originalWriter

		response := CachedResponse{
			Status:      bufferedWriter.Status(),
			ContentType: originalWriter.Header().Get("Content-Type"),
			Body:        bytes.Clone(bufferedWriter.body.Bytes()),
		}
		if err := store.Complete(c.Request.Context(), tokenHash, requestHash, response); err != nil {
			log.Printf("idempotency response could not be stored: %v", err)
			originalWriter.Header().Set("Content-Type", "application/json; charset=utf-8")
			originalWriter.WriteHeader(http.StatusServiceUnavailable)
			if _, writeErr := io.WriteString(originalWriter, `{"error":"idempotency result could not be stored"}`); writeErr != nil {
				log.Printf("write idempotency storage error response failed: %v", writeErr)
			}
			return
		}
		originalWriter.WriteHeader(response.Status)
		if _, err := originalWriter.Write(response.Body); err != nil {
			log.Printf("write idempotent response failed: %v", err)
		}
	}
}

type bufferedResponseWriter struct {
	gin.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *bufferedResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *bufferedResponseWriter) WriteHeaderNow() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
}

func (w *bufferedResponseWriter) Write(body []byte) (int, error) {
	w.WriteHeaderNow()
	return w.body.Write(body)
}

func (w *bufferedResponseWriter) WriteString(body string) (int, error) {
	w.WriteHeaderNow()
	return w.body.WriteString(body)
}

func (w *bufferedResponseWriter) Status() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func (w *bufferedResponseWriter) Size() int {
	return w.body.Len()
}

func (w *bufferedResponseWriter) Written() bool {
	return w.status != 0 || w.body.Len() != 0
}

func (w *bufferedResponseWriter) Flush() {
	w.WriteHeaderNow()
}

func hash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}
