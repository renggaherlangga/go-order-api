package order

import (
	"context"
	"errors"
	"testing"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
	"github.com/renggaherlangga/go-order-api/internal/menu"
)

type menusInMemory map[int64]menu.Menu

func (m menusInMemory) GetMany(_ context.Context, ids []int64) (map[int64]menu.Menu, error) {
	out := map[int64]menu.Menu{}
	for _, id := range ids {
		if v, ok := m[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

// ordersInMemory is a Repository kept in a map. Setting raceLost makes the next
// UpdateStatus behave as if another request changed the order first.
type ordersInMemory struct {
	orders   map[int64]Order
	nextID   int64
	raceLost bool
}

func newOrdersInMemory() *ordersInMemory {
	return &ordersInMemory{orders: map[int64]Order{}}
}

func (r *ordersInMemory) Create(_ context.Context, o *Order) error {
	r.nextID++
	o.ID = r.nextID
	r.orders[o.ID] = *o
	return nil
}

func (r *ordersInMemory) Get(_ context.Context, id int64) (Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

func (r *ordersInMemory) UpdateStatus(_ context.Context, id int64, from, to Status) (bool, error) {
	o, ok := r.orders[id]
	if !ok || o.Status != from || r.raceLost {
		return false, nil
	}
	o.Status = to
	r.orders[id] = o
	return true, nil
}

var testMenus = menusInMemory{
	1: {ID: 1, Name: "Kopi Susu", Price: 25000, Available: true},
	2: {ID: 2, Name: "Croissant", Price: 18000, Available: true},
	3: {ID: 3, Name: "Sold Out Cake", Price: 30000, Available: false},
}

func newTestService() (*Service, *ordersInMemory) {
	orders := newOrdersInMemory()
	return NewService(orders, testMenus, 10), orders
}

func validationFields(t *testing.T, err error) map[string]string {
	t.Helper()
	e, ok := apperror.As(err)
	if !ok || e.Code != "validation_failed" {
		t.Fatalf("got %v, want a validation error", err)
	}
	return e.Fields
}

func TestCreateTakesPricesFromTheMenu(t *testing.T) {
	svc, _ := newTestService()
	o, err := svc.Create(context.Background(), CreateInput{
		CustomerName: "Budi",
		Items: []ItemInput{
			{MenuID: 1, Qty: 2, Note: " less sugar "},
			{MenuID: 2, Qty: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 2 x 25,000 + 18,000 = 68,000, plus 10% tax.
	if o.Subtotal != 68000 || o.Tax != 6800 || o.Total != 74800 {
		t.Errorf("subtotal, tax, total = %d, %d, %d; want 68000, 6800, 74800", o.Subtotal, o.Tax, o.Total)
	}
	if o.Status != StatusPending || o.ID == 0 {
		t.Errorf("got status %q and id %d", o.Status, o.ID)
	}
	first := o.Items[0]
	if first.Name != "Kopi Susu" || first.Price != 25000 || first.LineTotal != 50000 || first.Note != "less sugar" {
		t.Errorf("first item = %+v", first)
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		in    CreateInput
		field string
	}{
		{"no customer", CreateInput{Items: []ItemInput{{MenuID: 1, Qty: 1}}}, "customer_name"},
		{"no items", CreateInput{CustomerName: "Budi"}, "items"},
		{"zero quantity", CreateInput{CustomerName: "Budi", Items: []ItemInput{{MenuID: 1, Qty: 0}}}, "items[0].qty"},
		{"quantity too high", CreateInput{CustomerName: "Budi", Items: []ItemInput{{MenuID: 1, Qty: maxQty + 1}}}, "items[0].qty"},
		{"bad menu id", CreateInput{CustomerName: "Budi", Items: []ItemInput{{MenuID: 0, Qty: 1}}}, "items[0].menu_id"},
		{"unknown menu", CreateInput{CustomerName: "Budi", Items: []ItemInput{{MenuID: 99, Qty: 1}}}, "items[0].menu_id"},
		{"unavailable menu", CreateInput{CustomerName: "Budi", Items: []ItemInput{{MenuID: 1, Qty: 1}, {MenuID: 3, Qty: 1}}}, "items[1].menu_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, orders := newTestService()
			_, err := svc.Create(context.Background(), tt.in)
			fields := validationFields(t, err)
			if _, ok := fields[tt.field]; !ok {
				t.Errorf("fields = %v, want a problem with %q", fields, tt.field)
			}
			if len(orders.orders) != 0 {
				t.Error("an invalid order was saved")
			}
		})
	}
}

func TestCreateReportsEveryProblemAtOnce(t *testing.T) {
	svc, _ := newTestService()
	_, err := svc.Create(context.Background(), CreateInput{
		Items: []ItemInput{{MenuID: 3, Qty: 1}, {MenuID: 1, Qty: 0}},
	})
	fields := validationFields(t, err)
	for _, want := range []string{"customer_name", "items[0].menu_id", "items[1].qty"} {
		if _, ok := fields[want]; !ok {
			t.Errorf("fields = %v, want a problem with %q", fields, want)
		}
	}
}

func TestPercentOfRoundsHalfUp(t *testing.T) {
	tests := []struct{ amount, percent, want int64 }{
		{68000, 10, 6800},
		{12345, 10, 1235}, // 1,234.5 rounds up
		{12344, 10, 1234}, // 1,234.4 rounds down
		{999, 11, 110},    // 109.89
		{50000, 0, 0},
	}
	for _, tt := range tests {
		if got := percentOf(tt.amount, tt.percent); got != tt.want {
			t.Errorf("percentOf(%d, %d) = %d, want %d", tt.amount, tt.percent, got, tt.want)
		}
	}
}

func TestStatusTransitions(t *testing.T) {
	all := []Status{StatusPending, StatusPaid, StatusCompleted, StatusCancelled}
	allowed := map[[2]Status]bool{
		{StatusPending, StatusPaid}:      true,
		{StatusPending, StatusCancelled}: true,
		{StatusPaid, StatusCompleted}:    true,
	}
	for _, from := range all {
		for _, to := range all {
			want := allowed[[2]Status{from, to}]
			if got := from.CanMoveTo(to); got != want {
				t.Errorf("%s -> %s allowed = %v, want %v", from, to, got, want)
			}
		}
	}
}

func placeOrder(t *testing.T, svc *Service) Order {
	t.Helper()
	o, err := svc.Create(context.Background(), CreateInput{
		CustomerName: "Budi",
		Items:        []ItemInput{{MenuID: 1, Qty: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestUpdateStatusFollowsTheLifecycle(t *testing.T) {
	svc, _ := newTestService()
	o := placeOrder(t, svc)
	for _, next := range []Status{StatusPaid, StatusCompleted} {
		got, err := svc.UpdateStatus(context.Background(), o.ID, next)
		if err != nil {
			t.Fatalf("move to %s: %v", next, err)
		}
		if got.Status != next {
			t.Fatalf("status = %s, want %s", got.Status, next)
		}
	}
}

func TestUpdateStatusRejectsAForbiddenTransition(t *testing.T) {
	svc, _ := newTestService()
	o := placeOrder(t, svc)
	_, err := svc.UpdateStatus(context.Background(), o.ID, StatusCompleted)
	if e, ok := apperror.As(err); !ok || e.Code != "invalid_status_transition" {
		t.Fatalf("got %v, want invalid_status_transition", err)
	}
}

func TestUpdateStatusReportsALostRace(t *testing.T) {
	svc, orders := newTestService()
	o := placeOrder(t, svc)
	orders.raceLost = true
	_, err := svc.UpdateStatus(context.Background(), o.ID, StatusPaid)
	if e, ok := apperror.As(err); !ok || e.Kind != apperror.KindConflict || e.Code != "status_changed" {
		t.Fatalf("got %v, want a status_changed conflict", err)
	}
}

func TestUpdateStatusRejectsAnUnknownStatus(t *testing.T) {
	svc, _ := newTestService()
	o := placeOrder(t, svc)
	fields := validationFields(t, func() error {
		_, err := svc.UpdateStatus(context.Background(), o.ID, "shipped")
		return err
	}())
	if _, ok := fields["status"]; !ok {
		t.Errorf("fields = %v, want a problem with status", fields)
	}
}

func TestUpdateStatusOfAMissingOrder(t *testing.T) {
	svc, _ := newTestService()
	_, err := svc.UpdateStatus(context.Background(), 404, StatusPaid)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}
