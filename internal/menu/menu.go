// Package menu manages the items a customer can order.
package menu

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
)

// Menu is one item on sale. Price is in whole rupiah.
type Menu struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Price     int64     `json:"price"`
	Available bool      `json:"available"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Input is the part of a menu a client can write, for both create and update.
type Input struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Price    int64  `json:"price"`
	// Available defaults to true when it is left out.
	Available *bool `json:"available"`
}

type ListFilter struct {
	Category      string
	AvailableOnly bool
	Page          int
	Limit         int
}

var ErrNotFound = apperror.NotFound("menu_not_found", "menu not found")

// Repository stores menus. Get and Update return ErrNotFound for a missing menu.
type Repository interface {
	List(ctx context.Context, f ListFilter) (menus []Menu, total int, err error)
	Get(ctx context.Context, id int64) (Menu, error)
	Create(ctx context.Context, m *Menu) error
	Update(ctx context.Context, m *Menu) error
}

const (
	maxNameLen     = 100
	maxCategoryLen = 50
	maxPrice       = 100_000_000
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]Menu, int, error) {
	f.Category = strings.TrimSpace(f.Category)
	return s.repo.List(ctx, f)
}

func (s *Service) Get(ctx context.Context, id int64) (Menu, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, in Input) (Menu, error) {
	m, err := in.validate()
	if err != nil {
		return Menu{}, err
	}
	if err := s.repo.Create(ctx, &m); err != nil {
		return Menu{}, fmt.Errorf("create menu: %w", err)
	}
	return m, nil
}

// Update replaces every writable field of the menu.
func (s *Service) Update(ctx context.Context, id int64, in Input) (Menu, error) {
	m, err := in.validate()
	if err != nil {
		return Menu{}, err
	}
	m.ID = id
	if err := s.repo.Update(ctx, &m); err != nil {
		return Menu{}, fmt.Errorf("update menu %d: %w", id, err)
	}
	return s.repo.Get(ctx, id)
}

func (in Input) validate() (Menu, error) {
	name := strings.TrimSpace(in.Name)
	category := strings.TrimSpace(in.Category)
	var v apperror.Validation

	switch {
	case name == "":
		v.Add("name", "is required")
	case utf8.RuneCountInString(name) > maxNameLen:
		v.Add("name", fmt.Sprintf("must be at most %d characters", maxNameLen))
	}
	switch {
	case category == "":
		v.Add("category", "is required")
	case utf8.RuneCountInString(category) > maxCategoryLen:
		v.Add("category", fmt.Sprintf("must be at most %d characters", maxCategoryLen))
	}
	switch {
	case in.Price <= 0:
		v.Add("price", "must be greater than 0")
	case in.Price > maxPrice:
		v.Add("price", fmt.Sprintf("must be at most %d", maxPrice))
	}
	if err := v.Err(); err != nil {
		return Menu{}, err
	}

	available := true
	if in.Available != nil {
		available = *in.Available
	}
	return Menu{Name: name, Category: category, Price: in.Price, Available: available}, nil
}
