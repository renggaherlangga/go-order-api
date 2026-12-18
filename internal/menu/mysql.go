package menu

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const columns = "id, name, category, price, available, created_at, updated_at"

// MySQLRepository stores menus in the menus table.
type MySQLRepository struct {
	db *sql.DB
}

func NewMySQLRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

func (r *MySQLRepository) List(ctx context.Context, f ListFilter) ([]Menu, int, error) {
	var (
		conds []string
		args  []any
	)
	if f.Category != "" {
		conds = append(conds, "category = ?")
		args = append(args, f.Category)
	}
	if f.AvailableOnly {
		conds = append(conds, "available = 1")
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM menus"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count menus: %w", err)
	}

	query := "SELECT " + columns + " FROM menus" + where + " ORDER BY category, name, id LIMIT ? OFFSET ?"
	rows, err := r.db.QueryContext(ctx, query, append(args, f.Limit, (f.Page-1)*f.Limit)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list menus: %w", err)
	}
	defer rows.Close()

	menus := make([]Menu, 0, f.Limit)
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		menus = append(menus, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list menus: %w", err)
	}
	return menus, total, nil
}

func (r *MySQLRepository) Get(ctx context.Context, id int64) (Menu, error) {
	m, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM menus WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Menu{}, ErrNotFound
	}
	return m, err
}

// GetMany returns the menus with the given IDs, keyed by ID. IDs that do not
// exist are simply missing from the result.
func (r *MySQLRepository) GetMany(ctx context.Context, ids []int64) (map[int64]Menu, error) {
	found := make(map[int64]Menu, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM menus WHERE id IN ("+placeholders+")", args...)
	if err != nil {
		return nil, fmt.Errorf("get menus: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		found[m.ID] = m
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get menus: %w", err)
	}
	return found, nil
}

func (r *MySQLRepository) Create(ctx context.Context, m *Menu) error {
	now := time.Now().UTC().Truncate(time.Millisecond)
	res, err := r.db.ExecContext(ctx,
		"INSERT INTO menus (name, category, price, available, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		m.Name, m.Category, m.Price, m.Available, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert menu: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("insert menu: %w", err)
	}
	m.ID, m.CreatedAt, m.UpdatedAt = id, now, now
	return nil
}

func (r *MySQLRepository) Update(ctx context.Context, m *Menu) error {
	now := time.Now().UTC().Truncate(time.Millisecond)
	res, err := r.db.ExecContext(ctx,
		"UPDATE menus SET name = ?, category = ?, price = ?, available = ?, updated_at = ? WHERE id = ?",
		m.Name, m.Category, m.Price, m.Available, now, m.ID,
	)
	if err != nil {
		return fmt.Errorf("update menu: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update menu: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	m.UpdatedAt = now
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scan(s scanner) (Menu, error) {
	var m Menu
	err := s.Scan(&m.ID, &m.Name, &m.Category, &m.Price, &m.Available, &m.CreatedAt, &m.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Menu{}, fmt.Errorf("scan menu: %w", err)
	}
	return m, err
}
