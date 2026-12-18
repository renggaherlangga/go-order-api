package order

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MySQLRepository stores orders in the orders and order_items tables.
type MySQLRepository struct {
	db *sql.DB
}

func NewMySQLRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

// Create saves the order and its items in one transaction, so an order is never
// stored without its items.
func (r *MySQLRepository) Create(ctx context.Context, o *Order) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() // No effect once the transaction is committed.

	now := time.Now().UTC().Truncate(time.Millisecond)
	res, err := tx.ExecContext(ctx,
		`INSERT INTO orders (customer_name, status, subtotal, tax, total, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		o.CustomerName, o.Status, o.Subtotal, o.Tax, o.Total, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}

	rows := make([]string, len(o.Items))
	args := make([]any, 0, len(o.Items)*7)
	for i, it := range o.Items {
		rows[i] = "(?, ?, ?, ?, ?, ?, ?)"
		args = append(args, id, it.MenuID, it.Name, it.Price, it.Qty, it.Note, it.LineTotal)
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO order_items (order_id, menu_id, menu_name, price, qty, note, line_total) VALUES "+
			strings.Join(rows, ", "),
		args...,
	); err != nil {
		return fmt.Errorf("insert order items: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	o.ID, o.CreatedAt, o.UpdatedAt = id, now, now
	return nil
}

func (r *MySQLRepository) Get(ctx context.Context, id int64) (Order, error) {
	var o Order
	err := r.db.QueryRowContext(ctx,
		`SELECT id, customer_name, status, subtotal, tax, total, created_at, updated_at
		 FROM orders WHERE id = ?`, id,
	).Scan(&o.ID, &o.CustomerName, &o.Status, &o.Subtotal, &o.Tax, &o.Total, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT menu_id, menu_name, price, qty, note, line_total
		 FROM order_items WHERE order_id = ? ORDER BY id`, id,
	)
	if err != nil {
		return Order{}, fmt.Errorf("get order items: %w", err)
	}
	defer rows.Close()

	o.Items = []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.MenuID, &it.Name, &it.Price, &it.Qty, &it.Note, &it.LineTotal); err != nil {
			return Order{}, fmt.Errorf("scan order item: %w", err)
		}
		o.Items = append(o.Items, it)
	}
	if err := rows.Err(); err != nil {
		return Order{}, fmt.Errorf("get order items: %w", err)
	}
	return o, nil
}

func (r *MySQLRepository) UpdateStatus(ctx context.Context, id int64, from, to Status) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		"UPDATE orders SET status = ?, updated_at = ? WHERE id = ? AND status = ?",
		to, time.Now().UTC().Truncate(time.Millisecond), id, from,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}
