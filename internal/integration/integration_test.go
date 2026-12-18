//go:build integration

// Package integration runs the API against a real MySQL database.
//
// It needs a database it may write to, given as TEST_DB_DSN, for example:
//
//	TEST_DB_DSN='app:app@tcp(localhost:3307)/order_api_test' go test -tags=integration ./...
//
// Each test makes its own data, so tests do not depend on each other or on the
// seed data.
package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/database"
	"github.com/renggaherlangga/go-order-api/internal/menu"
	"github.com/renggaherlangga/go-order-api/internal/order"
	"github.com/renggaherlangga/go-order-api/internal/server"
)

const apiKey = "integration-test-key"

type env struct {
	db     *sql.DB
	router http.Handler
	orders *order.MySQLRepository
}

func setup(t *testing.T) env {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN is not set")
	}
	ctx := context.Background()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, quiet); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	menuRepo := menu.NewMySQLRepository(db)
	orderRepo := order.NewMySQLRepository(db)
	return env{
		db:     db,
		orders: orderRepo,
		router: server.NewRouter(server.Deps{
			Logger: quiet,
			DB:     db,
			Menus:  menu.NewService(menuRepo),
			Orders: order.NewService(orderRepo, menuRepo, 10),
			APIKey: apiKey,
		}),
	}
}

// call sends a request and decodes the "data" field of the response into out.
func (e env) call(t *testing.T, method, path string, body any, wantStatus int, out any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)

	if w.Code != wantStatus {
		t.Fatalf("%s %s: status = %d, want %d; body %s", method, path, w.Code, wantStatus, w.Body)
	}
	if out != nil {
		envelope := struct{ Data any }{Data: out}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

// uniqueCategory keeps the data of one test run apart from the others.
func uniqueCategory() string {
	return fmt.Sprintf("test-%d", time.Now().UnixNano())
}

func (e env) createMenu(t *testing.T, category, name string, price int64, available bool) menu.Menu {
	t.Helper()
	var m menu.Menu
	e.call(t, "POST", "/v1/menus", map[string]any{
		"name": name, "category": category, "price": price, "available": available,
	}, http.StatusCreated, &m)
	return m
}

func TestMigrateCanRunTwice(t *testing.T) {
	e := setup(t)
	if err := database.Migrate(context.Background(), e.db, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("second run: %v", err)
	}
}

func TestMenuCreateUpdateAndList(t *testing.T) {
	e := setup(t)
	category := uniqueCategory()
	latte := e.createMenu(t, category, "Latte", 27000, true)
	e.createMenu(t, category, "Old Cake", 15000, false)

	var updated menu.Menu
	e.call(t, "PUT", fmt.Sprintf("/v1/menus/%d", latte.ID), map[string]any{
		"name": "Caffe Latte", "category": category, "price": 29000,
	}, http.StatusOK, &updated)
	if updated.Name != "Caffe Latte" || updated.Price != 29000 || !updated.CreatedAt.Equal(latte.CreatedAt) {
		t.Errorf("updated = %+v", updated)
	}

	// Writing the same values again must still succeed, not look like "not found".
	e.call(t, "PUT", fmt.Sprintf("/v1/menus/%d", latte.ID), map[string]any{
		"name": "Caffe Latte", "category": category, "price": 29000,
	}, http.StatusOK, nil)

	var all, available []menu.Menu
	e.call(t, "GET", "/v1/menus?category="+category, nil, http.StatusOK, &all)
	e.call(t, "GET", "/v1/menus?available=true&category="+category, nil, http.StatusOK, &available)
	if len(all) != 2 || len(available) != 1 || available[0].ID != latte.ID {
		t.Errorf("all = %d menus, available = %+v", len(all), available)
	}
}

func TestOrderLifecycle(t *testing.T) {
	e := setup(t)
	category := uniqueCategory()
	coffee := e.createMenu(t, category, "Kopi Susu", 25000, true)
	bread := e.createMenu(t, category, "Croissant", 18000, true)

	var placed order.Order
	e.call(t, "POST", "/v1/orders", map[string]any{
		"customer_name": "Budi",
		"items": []map[string]any{
			{"menu_id": coffee.ID, "qty": 2, "note": "less sugar"},
			{"menu_id": bread.ID, "qty": 1},
		},
	}, http.StatusCreated, &placed)
	if placed.Total != 74800 {
		t.Errorf("total = %d, want 74800", placed.Total)
	}

	// The order keeps the price it was sold at, even if the menu changes later.
	e.call(t, "PUT", fmt.Sprintf("/v1/menus/%d", coffee.ID), map[string]any{
		"name": "Kopi Susu", "category": category, "price": 30000,
	}, http.StatusOK, nil)

	var stored order.Order
	e.call(t, "GET", fmt.Sprintf("/v1/orders/%d", placed.ID), nil, http.StatusOK, &stored)
	if len(stored.Items) != 2 || stored.Items[0].Price != 25000 || stored.Items[0].Note != "less sugar" {
		t.Errorf("stored items = %+v", stored.Items)
	}

	statusPath := fmt.Sprintf("/v1/orders/%d/status", placed.ID)
	e.call(t, "PATCH", statusPath, map[string]string{"status": "paid"}, http.StatusOK, nil)
	e.call(t, "PATCH", statusPath, map[string]string{"status": "completed"}, http.StatusOK, nil)
	e.call(t, "PATCH", statusPath, map[string]string{"status": "cancelled"}, http.StatusConflict, nil)
}

func TestOrderWithAnUnavailableMenuIsNotSaved(t *testing.T) {
	e := setup(t)
	category := uniqueCategory()
	gone := e.createMenu(t, category, "Sold Out", 20000, false)

	var before, after int
	count := func(n *int) {
		if err := e.db.QueryRow("SELECT COUNT(*) FROM orders").Scan(n); err != nil {
			t.Fatal(err)
		}
	}
	count(&before)
	e.call(t, "POST", "/v1/orders", map[string]any{
		"customer_name": "Budi",
		"items":         []map[string]any{{"menu_id": gone.ID, "qty": 1}},
	}, http.StatusBadRequest, nil)
	count(&after)
	if after != before {
		t.Errorf("orders went from %d to %d", before, after)
	}
}

// Many requests try to pay the same order at once. Exactly one may succeed.
func TestOnlyOneConcurrentStatusUpdateWins(t *testing.T) {
	e := setup(t)
	coffee := e.createMenu(t, uniqueCategory(), "Kopi Susu", 25000, true)
	var placed order.Order
	e.call(t, "POST", "/v1/orders", map[string]any{
		"customer_name": "Budi",
		"items":         []map[string]any{{"menu_id": coffee.ID, "qty": 1}},
	}, http.StatusCreated, &placed)

	const attempts = 10
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		wins int
	)
	start := make(chan struct{})
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := e.orders.UpdateStatus(context.Background(), placed.ID, order.StatusPending, order.StatusPaid)
			if err != nil {
				t.Error(err)
				return
			}
			if ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins != 1 {
		t.Errorf("%d updates succeeded, want exactly 1", wins)
	}
}
