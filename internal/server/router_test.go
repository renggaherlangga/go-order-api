package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/menu"
	"github.com/renggaherlangga/go-order-api/internal/order"
)

const testKey = "test-key-0123456789"

func init() { gin.SetMode(gin.TestMode) }

// These tests check the HTTP layer: routes, auth, status codes and the error
// shape. Business rules are tested in the menu and order packages.

type pinger struct{ err error }

func (p pinger) PingContext(context.Context) error { return p.err }

type menuRepo struct{ menus map[int64]menu.Menu }

func (r *menuRepo) List(context.Context, menu.ListFilter) ([]menu.Menu, int, error) {
	out := []menu.Menu{}
	for _, m := range r.menus {
		out = append(out, m)
	}
	return out, len(out), nil
}

func (r *menuRepo) Get(_ context.Context, id int64) (menu.Menu, error) {
	if m, ok := r.menus[id]; ok {
		return m, nil
	}
	return menu.Menu{}, menu.ErrNotFound
}

func (r *menuRepo) Create(_ context.Context, m *menu.Menu) error {
	m.ID = int64(len(r.menus) + 1)
	r.menus[m.ID] = *m
	return nil
}

func (r *menuRepo) Update(context.Context, *menu.Menu) error { return errors.New("database is down") }

func (r *menuRepo) GetMany(_ context.Context, ids []int64) (map[int64]menu.Menu, error) {
	out := map[int64]menu.Menu{}
	for _, id := range ids {
		if m, ok := r.menus[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

type orderRepo struct{}

func (orderRepo) Create(_ context.Context, o *order.Order) error { o.ID = 1; return nil }
func (orderRepo) Get(context.Context, int64) (order.Order, error) {
	return order.Order{}, order.ErrNotFound
}
func (orderRepo) UpdateStatus(context.Context, int64, order.Status, order.Status) (bool, error) {
	return false, nil
}

func newTestRouter(db pinger) *gin.Engine {
	menus := &menuRepo{menus: map[int64]menu.Menu{
		1: {ID: 1, Name: "Kopi Susu", Category: "coffee", Price: 25000, Available: true},
	}}
	return NewRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:     db,
		Menus:  menu.NewService(menus),
		Orders: order.NewService(orderRepo{}, menus, 10),
		APIKey: testKey,
	})
}

type errorResponse struct {
	Error struct {
		Code      string            `json:"code"`
		Fields    map[string]string `json:"fields"`
		RequestID string            `json:"request_id"`
	} `json:"error"`
}

func send(t *testing.T, r http.Handler, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func errorOf(t *testing.T, w *httptest.ResponseRecorder) errorResponse {
	t.Helper()
	var e errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("body %q is not JSON: %v", w.Body.String(), err)
	}
	return e
}

var withKey = map[string]string{"X-API-Key": testKey}

func TestErrorResponses(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		header     map[string]string
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{"write without a key", "POST", "/v1/menus", `{}`, nil, 401, "unauthorized", ""},
		{"wrong key", "POST", "/v1/menus", `{}`, map[string]string{"X-API-Key": "nope"}, 401, "unauthorized", ""},
		{"orders need a key to read", "GET", "/v1/orders/1", "", nil, 401, "unauthorized", ""},
		{"unknown JSON field", "POST", "/v1/menus", `{"name":"Latte","prise":1}`, withKey, 400, "invalid_json", ""},
		{"broken JSON", "POST", "/v1/menus", `{"name":`, withKey, 400, "invalid_json", ""},
		{"empty body", "POST", "/v1/menus", ``, withKey, 400, "invalid_json", ""},
		{"two JSON objects", "POST", "/v1/menus", `{} {}`, withKey, 400, "invalid_json", ""},
		{"wrong type", "POST", "/v1/menus", `{"price":"cheap"}`, withKey, 400, "validation_failed", "price"},
		{"invalid fields", "POST", "/v1/menus", `{"name":"Latte"}`, withKey, 400, "validation_failed", "category"},
		{"id is not a number", "GET", "/v1/menus/abc", "", nil, 400, "invalid_id", ""},
		{"missing menu", "GET", "/v1/menus/99", "", nil, 404, "menu_not_found", ""},
		{"missing order", "GET", "/v1/orders/7", "", withKey, 404, "order_not_found", ""},
		{"limit too high", "GET", "/v1/menus?limit=500", "", nil, 400, "validation_failed", "limit"},
		{"unknown route", "GET", "/v1/nothing", "", nil, 404, "route_not_found", ""},
		{"wrong method", "DELETE", "/v1/menus", "", nil, 405, "method_not_allowed", ""},
		{"unexpected failure", "PUT", "/v1/menus/1", `{"name":"Latte","category":"coffee","price":1000}`, withKey, 500, "internal_error", ""},
	}
	r := newTestRouter(pinger{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := send(t, r, tt.method, tt.path, tt.body, tt.header)
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			e := errorOf(t, w)
			if e.Error.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", e.Error.Code, tt.wantCode)
			}
			if tt.wantField != "" && e.Error.Fields[tt.wantField] == "" {
				t.Errorf("fields = %v, want a problem with %q", e.Error.Fields, tt.wantField)
			}
			if e.Error.RequestID == "" {
				t.Error("error has no request_id")
			}
		})
	}
}

func TestInternalErrorsDoNotLeakDetails(t *testing.T) {
	w := send(t, newTestRouter(pinger{}), "PUT", "/v1/menus/1",
		`{"name":"Latte","category":"coffee","price":1000}`, withKey)
	if strings.Contains(w.Body.String(), "database is down") {
		t.Errorf("response shows the internal error: %s", w.Body)
	}
}

func TestCreateMenu(t *testing.T) {
	w := send(t, newTestRouter(pinger{}), "POST", "/v1/menus",
		`{"name":"Latte","category":"coffee","price":27000}`, withKey)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d; body %s", w.Code, w.Body)
	}
	if got := w.Header().Get("Location"); got != "/v1/menus/2" {
		t.Errorf("Location = %q", got)
	}
	var body struct{ Data menu.Menu }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Name != "Latte" || body.Data.Price != 27000 {
		t.Errorf("data = %+v", body.Data)
	}
}

func TestListMenusIsPublic(t *testing.T) {
	w := send(t, newTestRouter(pinger{}), "GET", "/v1/menus?page=1&limit=10", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", w.Code, w.Body)
	}
	var body struct {
		Data []menu.Menu
		Meta struct{ Page, Limit, Total int }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 1 || body.Meta.Total != 1 || body.Meta.Limit != 10 {
		t.Errorf("got %+v", body)
	}
}

func TestCreateOrder(t *testing.T) {
	w := send(t, newTestRouter(pinger{}), "POST", "/v1/orders",
		`{"customer_name":"Budi","items":[{"menu_id":1,"qty":2}]}`, withKey)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d; body %s", w.Code, w.Body)
	}
	var body struct{ Data order.Order }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Total != 55000 {
		t.Errorf("total = %d, want 55000", body.Data.Total)
	}
}

func TestRequestID(t *testing.T) {
	r := newTestRouter(pinger{})

	w := send(t, r, "GET", "/healthz", "", map[string]string{"X-Request-ID": "abc-123"})
	if got := w.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Errorf("a valid incoming ID should be kept, got %q", got)
	}

	w = send(t, r, "GET", "/healthz", "", map[string]string{"X-Request-ID": "bad id\n"})
	if got := w.Header().Get("X-Request-ID"); got == "" || got == "bad id\n" {
		t.Errorf("an invalid incoming ID should be replaced, got %q", got)
	}
}

func TestHealth(t *testing.T) {
	if w := send(t, newTestRouter(pinger{}), "GET", "/healthz", "", nil); w.Code != http.StatusOK {
		t.Errorf("healthy: status = %d", w.Code)
	}
	down := pinger{err: errors.New("connection refused")}
	if w := send(t, newTestRouter(down), "GET", "/healthz", "", nil); w.Code != http.StatusServiceUnavailable {
		t.Errorf("database down: status = %d", w.Code)
	}
}
