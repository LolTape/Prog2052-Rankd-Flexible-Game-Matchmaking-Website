package handler

import (
	"encoding/json"
	"matchmaker/internal/consts"
	"matchmaker/internal/model"
	"matchmaker/internal/queue"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleRequests(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
	}{
		{
			name:           "server health check",
			method:         http.MethodGet,
			path:           consts.DEFAULT_PATH,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "get queue",
			method:         http.MethodGet,
			path:           consts.GET_QUEUE_PATH,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "unknown GET route",
			method:         http.MethodGet,
			path:           "/unknown",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "unknown POST route",
			method:         http.MethodPost,
			path:           "/unknown",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "unknown DELETE route",
			method:         http.MethodDelete,
			path:           "/unknown",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "unsupported PUT method",
			method:         http.MethodPut,
			path:           consts.DEFAULT_PATH,
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "unsupported PATCH method",
			method:         http.MethodPatch,
			path:           consts.DEFAULT_PATH,
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "remove without player ID",
			method:         http.MethodDelete,
			path:           consts.REMOVE_FROM_QUEUE_PATH,
			expectedStatus: http.StatusBadRequest,
		},
	}

	// No database is needed for these tests.
	queueHandler := &queue.Handler{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				tt.method,
				tt.path,
				nil,
			)

			recorder := httptest.NewRecorder()

			HandleRequests(
				recorder,
				req,
				queueHandler,
			)

			if recorder.Code != tt.expectedStatus {
				t.Errorf(
					"expected status %d, got %d",
					tt.expectedStatus,
					recorder.Code,
				)
			}
		})
	}
}

func TestHealthCheckResponse(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodGet,
		consts.DEFAULT_PATH,
		nil,
	)

	recorder := httptest.NewRecorder()

	HandleRequests(
		recorder,
		req,
		&queue.Handler{},
	)

	expected := "Matchmaking server is running!"

	if recorder.Body.String() != expected {
		t.Errorf(
			"expected %q, got %q",
			expected,
			recorder.Body.String(),
		)
	}
}

func TestGetQueueResponse(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodGet,
		consts.GET_QUEUE_PATH,
		nil,
	)

	recorder := httptest.NewRecorder()

	HandleRequests(
		recorder,
		req,
		&queue.Handler{},
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d",
			recorder.Code,
		)
	}

	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Error("expected application/json content type")
	}

	var entries []model.QueueEntry

	if err := json.Unmarshal(recorder.Body.Bytes(), &entries); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
}

func TestRemoveQueueMissingPlayerID(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodDelete,
		consts.REMOVE_FROM_QUEUE_PATH,
		nil,
	)

	recorder := httptest.NewRecorder()

	HandleRequests(
		recorder,
		req,
		&queue.Handler{},
	)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}
}

func TestMethodNotAllowedHeader(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPut,
		consts.DEFAULT_PATH,
		nil,
	)

	recorder := httptest.NewRecorder()

	HandleRequests(
		recorder,
		req,
		&queue.Handler{},
	)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status 405, got %d",
			recorder.Code,
		)
	}

	expected := "GET, POST, DELETE"

	if recorder.Header().Get("Allow") != expected {
		t.Errorf(
			"expected Allow header %q, got %q",
			expected,
			recorder.Header().Get("Allow"),
		)
	}
}
