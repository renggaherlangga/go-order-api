-- Runs once, when the MySQL container starts with an empty volume.
-- A separate database for the integration tests, so they never touch your dev data.
CREATE DATABASE IF NOT EXISTS order_api_test;
GRANT ALL PRIVILEGES ON order_api_test.* TO 'app'@'%';
