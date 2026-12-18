// Package order places orders and moves them through their statuses.
package order

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
	"github.com/renggaherlangga/go-order-api/internal/menu"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusPaid      Status = "paid"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
)

// transitions lists where each status may go next. Completed and cancelled
// orders are final.
var transitions = map[Status][]Status{
	StatusPending: {StatusPaid, StatusCancelled},
	StatusPaid:    {StatusCompleted},
}

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusPaid, StatusCompleted, StatusCancelled:
		return true
	}
	return false
}

func (s Status) CanMoveTo(next Status) bool {
	for _, allowed := range transitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// Order amounts are in whole rupiah.
type Order struct {
	ID           int64     `json:"id"`
	CustomerName string    `json:"customer_name"`
	Status       Status    `json:"status"`
	Items        []Item    `json:"items"`
	Subtotal     int64     `json:"subtotal"`
	Tax          int64     `json:"tax"`
	Total        int64     `json:"total"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Item keeps the menu name and price from the moment the order was placed.
type Item struct {
	MenuID    int64  `json:"menu_id"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
	Qty       int    `json:"qty"`
	Note      string `json:"note,omitempty"`
	LineTotal int64  `json:"line_total"`
}

// CreateInput has no prices on purpose: the service reads them from the menu,
// so a client cannot choose what it pays.
type CreateInput struct {
	CustomerName string      `json:"customer_name"`
	Items        []ItemInput `json:"items"`
}

type ItemInput struct {
	MenuID int64  `json:"menu_id"`
	Qty    int    `json:"qty"`
	Note   string `json:"note"`
}

var ErrNotFound = apperror.NotFound("order_not_found", "order not found")

// Repository stores orders. Get returns ErrNotFound for a missing order.
type Repository interface {
	Create(ctx context.Context, o *Order) error
	Get(ctx context.Context, id int64) (Order, error)
	// UpdateStatus sets the status to `to` only while it is still `from`, in one
	// statement. It returns false when the order is missing or its status has
	// already changed.
	UpdateStatus(ctx context.Context, id int64, from, to Status) (bool, error)
}

// MenuReader looks up menus by ID. Missing IDs are left out of the result.
type MenuReader interface {
	GetMany(ctx context.Context, ids []int64) (map[int64]menu.Menu, error)
}

const (
	maxCustomerLen = 100
	maxItems       = 50
	maxQty         = 99
	maxNoteLen     = 200
)

type Service struct {
	orders     Repository
	menus      MenuReader
	taxPercent int64
}

func NewService(orders Repository, menus MenuReader, taxPercent int) *Service {
	return &Service{orders: orders, menus: menus, taxPercent: int64(taxPercent)}
}

func (s *Service) Get(ctx context.Context, id int64) (Order, error) {
	return s.orders.Get(ctx, id)
}

// Create places a pending order. Prices come from the menu at this moment.
func (s *Service) Create(ctx context.Context, in CreateInput) (Order, error) {
	customer := strings.TrimSpace(in.CustomerName)
	var v apperror.Validation

	switch {
	case customer == "":
		v.Add("customer_name", "is required")
	case utf8.RuneCountInString(customer) > maxCustomerLen:
		v.Add("customer_name", fmt.Sprintf("must be at most %d characters", maxCustomerLen))
	}
	switch {
	case len(in.Items) == 0:
		v.Add("items", "must contain at least one item")
	case len(in.Items) > maxItems:
		v.Add("items", fmt.Sprintf("must contain at most %d items", maxItems))
	}

	ids := make([]int64, 0, len(in.Items))
	seen := make(map[int64]bool, len(in.Items))
	for i, it := range in.Items {
		field := fmt.Sprintf("items[%d]", i)
		if it.MenuID < 1 {
			v.Add(field+".menu_id", "must be a positive integer")
		} else if !seen[it.MenuID] {
			seen[it.MenuID] = true
			ids = append(ids, it.MenuID)
		}
		if it.Qty < 1 || it.Qty > maxQty {
			v.Add(field+".qty", fmt.Sprintf("must be between 1 and %d", maxQty))
		}
		if utf8.RuneCountInString(strings.TrimSpace(it.Note)) > maxNoteLen {
			v.Add(field+".note", fmt.Sprintf("must be at most %d characters", maxNoteLen))
		}
	}
	if len(in.Items) > maxItems {
		return Order{}, v.Err()
	}

	// Look the menus up even if other fields are invalid, so the client also
	// learns about missing or sold-out menus in the same response.
	menus, err := s.menus.GetMany(ctx, ids)
	if err != nil {
		return Order{}, fmt.Errorf("look up menus: %w", err)
	}

	o := Order{CustomerName: customer, Status: StatusPending, Items: make([]Item, 0, len(in.Items))}
	for i, it := range in.Items {
		if it.MenuID < 1 {
			continue // Already reported above.
		}
		m, ok := menus[it.MenuID]
		field := fmt.Sprintf("items[%d].menu_id", i)
		if !ok {
			v.Add(field, "menu does not exist")
			continue
		}
		if !m.Available {
			v.Add(field, "menu is not available")
			continue
		}
		line := m.Price * int64(it.Qty)
		o.Items = append(o.Items, Item{
			MenuID:    m.ID,
			Name:      m.Name,
			Price:     m.Price,
			Qty:       it.Qty,
			Note:      strings.TrimSpace(it.Note),
			LineTotal: line,
		})
		o.Subtotal += line
	}
	if err := v.Err(); err != nil {
		return Order{}, err
	}

	o.Tax = percentOf(o.Subtotal, s.taxPercent)
	o.Total = o.Subtotal + o.Tax

	if err := s.orders.Create(ctx, &o); err != nil {
		return Order{}, fmt.Errorf("create order: %w", err)
	}
	return o, nil
}

// UpdateStatus moves an order to a new status if the transition is allowed.
//
// Two requests may try to change the same order at once, for example two
// cashiers pressing "paid". The repository only writes if the status is still
// the one read here, so exactly one of them wins and the other gets a conflict.
func (s *Service) UpdateStatus(ctx context.Context, id int64, to Status) (Order, error) {
	if !to.Valid() {
		var v apperror.Validation
		v.Add("status", "must be one of pending, paid, completed, cancelled")
		return Order{}, v.Err()
	}

	current, err := s.orders.Get(ctx, id)
	if err != nil {
		return Order{}, err
	}
	if !current.Status.CanMoveTo(to) {
		return Order{}, apperror.Conflict("invalid_status_transition",
			fmt.Sprintf("cannot change status from %s to %s", current.Status, to))
	}

	ok, err := s.orders.UpdateStatus(ctx, id, current.Status, to)
	if err != nil {
		return Order{}, fmt.Errorf("update order %d status: %w", id, err)
	}
	if !ok {
		return Order{}, apperror.Conflict("status_changed",
			"the order was changed by another request; reload it and try again")
	}
	return s.orders.Get(ctx, id)
}

// percentOf returns p percent of amount, rounded half up to a whole rupiah.
func percentOf(amount, p int64) int64 {
	return (amount*p + 50) / 100
}
