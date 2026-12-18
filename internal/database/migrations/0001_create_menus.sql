-- Prices are whole rupiah. Integers avoid the rounding errors of floating point.
CREATE TABLE menus (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(100)    NOT NULL,
    category   VARCHAR(50)     NOT NULL,
    price      BIGINT          NOT NULL,
    available  TINYINT(1)      NOT NULL DEFAULT 1,
    created_at DATETIME(3)     NOT NULL,
    updated_at DATETIME(3)     NOT NULL,
    KEY idx_menus_category_name (category, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
