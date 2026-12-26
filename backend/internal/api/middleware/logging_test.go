package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

func TestRequestLogging(t *testing.T) {
	var output bytes.Buffer
	log := zerolog.New(zerolog.SyncWriter(&output))
	router := gin.New()
	router.Use(Logger(&log), CORS())
	router.GET("/test", func(c *gin.Context) {
		zerolog.Ctx(c.Request.Context()).Info().Str("marker", c.Query("marker")).Msg("handler")
		c.Status(http.StatusOK)
	})

	var wg sync.WaitGroup
	markers := []string{"first", "second"}
	responses := make([]*httptest.ResponseRecorder, len(markers))
	for i, marker := range markers {
		responses[i] = httptest.NewRecorder()
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/test?marker="+marker, nil)
			req.Header.Set("X-Request-ID", "client-supplied")
			router.ServeHTTP(responses[i], req)
		}()
	}
	wg.Wait()

	preflight := httptest.NewRecorder()
	router.ServeHTTP(preflight, httptest.NewRequest(http.MethodOptions, "/test", nil))
	if preflight.Code != http.StatusNoContent {
		t.Fatalf("unexpected preflight status %d", preflight.Code)
	}

	want := map[string]string{}
	for i, recorder := range append(responses, preflight) {
		id := recorder.Header().Get("X-Request-ID")
		if _, err := uuid.Parse(id); err != nil {
			t.Fatalf("invalid request ID %q", id)
		}
		if _, exists := want[id]; exists {
			t.Fatalf("duplicate request ID %q", id)
		}
		want[id] = ""
		if i < len(markers) {
			want[id] = markers[i]
		}
	}

	access, handlers := map[string]int{}, map[string]int{}
	decoder := json.NewDecoder(&output)
	for decoder.More() {
		var entry struct {
			ID      string `json:"request_id"`
			Message string `json:"message"`
			Marker  string `json:"marker"`
		}
		if err := decoder.Decode(&entry); err != nil {
			t.Fatal(err)
		}
		if marker, ok := want[entry.ID]; !ok {
			t.Fatalf("unknown log request ID %q", entry.ID)
		} else if entry.Message == "handler" {
			handlers[entry.ID]++
			if entry.Marker != marker {
				t.Fatalf("handler logged marker %q for request %q", entry.Marker, marker)
			}
		} else if entry.Message == "HTTP request" {
			access[entry.ID]++
		}
	}
	for id, marker := range want {
		if access[id] != 1 || (marker != "" && handlers[id] != 1) {
			t.Errorf("unexpected logs for %q: %d access, %d handler", id, access[id], handlers[id])
		}
	}
}
