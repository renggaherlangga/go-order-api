CREATE TABLE orders (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    customer_name VARCHAR(100)    NOT NULL,
    status        VARCHAR(20)     NOT NULL,
    subtotal      BIGINT          NOT NULL,
    tax           BIGINT          NOT NULL,
    total         BIGINT          NOT NULL,
    created_at    DATETIME(3)     NOT NULL,
    updated_at    DATETIME(3)     NOT NULL,
    KEY idx_orders_status_created (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Name and price are copied from the menu when the order is placed, so changing
-- a menu later does not change orders that were already made.
CREATE TABLE order_items (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_id   BIGINT UNSIGNED NOT NULL,
    menu_id    BIGINT UNSIGNED NOT NULL,
    menu_name  VARCHAR(100)    NOT NULL,
    price      BIGINT          NOT NULL,
    qty        INT             NOT NULL,
    note       VARCHAR(200)    NOT NULL DEFAULT '',
    line_total BIGINT          NOT NULL,
    KEY idx_order_items_order (order_id),
    CONSTRAINT fk_order_items_order FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT fk_order_items_menu FOREIGN KEY (menu_id) REFERENCES menus (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
