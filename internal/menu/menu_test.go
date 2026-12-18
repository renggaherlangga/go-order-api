package menu

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
)

// memoryRepo is a Repository kept in a map, for tests.
type memoryRepo struct {
	menus  map[int64]Menu
	nextID int64
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{menus: map[int64]Menu{}}
}

func (r *memoryRepo) List(_ context.Context, _ ListFilter) ([]Menu, int, error) {
	var out []Menu
	for _, m := range r.menus {
		out = append(out, m)
	}
	return out, len(out), nil
}

func (r *memoryRepo) Get(_ context.Context, id int64) (Menu, error) {
	m, ok := r.menus[id]
	if !ok {
		return Menu{}, ErrNotFound
	}
	return m, nil
}

func (r *memoryRepo) Create(_ context.Context, m *Menu) error {
	r.nextID++
	m.ID = r.nextID
	r.menus[m.ID] = *m
	return nil
}

func (r *memoryRepo) Update(_ context.Context, m *Menu) error {
	if _, ok := r.menus[m.ID]; !ok {
		return ErrNotFound
	}
	r.menus[m.ID] = *m
	return nil
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		in    Input
		field string
	}{
		{"empty name", Input{Name: "  ", Category: "coffee", Price: 1000}, "name"},
		// 101 characters that are 2 bytes each: the limit counts characters, not bytes.
		{"name too long", Input{Name: strings.Repeat("é", 101), Category: "coffee", Price: 1000}, "name"},
		{"empty category", Input{Name: "Latte", Price: 1000}, "category"},
		{"zero price", Input{Name: "Latte", Category: "coffee"}, "price"},
		{"negative price", Input{Name: "Latte", Category: "coffee", Price: -1}, "price"},
		{"price too high", Input{Name: "Latte", Category: "coffee", Price: maxPrice + 1}, "price"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewService(newMemoryRepo()).Create(context.Background(), tt.in)
			e, ok := apperror.As(err)
			if !ok || e.Code != "validation_failed" {
				t.Fatalf("got %v, want a validation error", err)
			}
			if _, ok := e.Fields[tt.field]; !ok {
				t.Errorf("fields = %v, want a problem with %q", e.Fields, tt.field)
			}
		})
	}
}

func TestCreateReportsEveryInvalidField(t *testing.T) {
	_, err := NewService(newMemoryRepo()).Create(context.Background(), Input{})
	e, _ := apperror.As(err)
	if e == nil || len(e.Fields) != 3 {
		t.Fatalf("got %v, want problems with name, category and price", err)
	}
}

func TestCreateTrimsTextAndDefaultsToAvailable(t *testing.T) {
	m, err := NewService(newMemoryRepo()).Create(context.Background(),
		Input{Name: "  Latte ", Category: " coffee", Price: 25000})
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Latte" || m.Category != "coffee" || !m.Available || m.ID == 0 {
		t.Errorf("got %+v", m)
	}
}

func TestCreateKeepsAvailableFalse(t *testing.T) {
	no := false
	m, err := NewService(newMemoryRepo()).Create(context.Background(),
		Input{Name: "Latte", Category: "coffee", Price: 25000, Available: &no})
	if err != nil {
		t.Fatal(err)
	}
	if m.Available {
		t.Error("available = true, want false")
	}
}

func TestUpdateMissingMenuReturnsNotFound(t *testing.T) {
	_, err := NewService(newMemoryRepo()).Update(context.Background(), 42,
		Input{Name: "Latte", Category: "coffee", Price: 25000})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}
