-- +goose Up
-- For the job that completes delivered orders the buyer has not answered.
CREATE INDEX orders_delivered_idx ON orders (delivered_at) WHERE status = 'delivered';

-- +goose Down
DROP INDEX orders_delivered_idx;
