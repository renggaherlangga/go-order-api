package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

func TestRecoveryTurnsAPanicInto500(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))

	r := gin.New()
	r.Use(RequestID(), Logger(log), Recovery(log))
	r.GET("/boom", func(*gin.Context) { panic("something broke") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"code":"internal_error"`) {
		t.Errorf("body = %s", w.Body)
	}
	if strings.Contains(w.Body.String(), "something broke") {
		t.Error("the panic message reached the client")
	}
	for _, want := range []string{"panic recovered", "something broke", "status=500"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log does not contain %q:\n%s", want, logs.String())
		}
	}
}

func TestValidRequestID(t *testing.T) {
	tests := map[string]bool{
		"abc-123":               true,
		"A_b.C":                 true,
		"":                      false,
		"has space":             false,
		"line\nbreak":           false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
	}
	for id, want := range tests {
		if got := validRequestID(id); got != want {
			t.Errorf("validRequestID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestDecodeJSONRejectsLargeBodies(t *testing.T) {
	r := gin.New()
	r.Use(RequestID())
	r.POST("/", func(c *gin.Context) {
		var v map[string]any
		if err := DecodeJSON(c, &v); err != nil {
			Error(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})

	big := `{"note":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(big)))

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "larger than 1 MB") {
		t.Errorf("status = %d, body = %s", w.Code, w.Body)
	}
}
