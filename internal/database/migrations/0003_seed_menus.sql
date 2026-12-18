-- Sample menus for a fictional coffee shop, so the API has data to try right away.
INSERT INTO menus (name, category, price, available, created_at, updated_at) VALUES
    ('Kopi Susu Gula Aren', 'coffee', 25000, 1, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3)),
    ('Americano', 'coffee', 22000, 1, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3)),
    ('Matcha Latte', 'non-coffee', 28000, 1, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3)),
    ('Es Teh Manis', 'non-coffee', 10000, 1, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3)),
    ('Nasi Goreng Kampung', 'food', 35000, 1, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3)),
    ('Croissant Butter', 'pastry', 18000, 0, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3));
