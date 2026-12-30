-- +goose Up
CREATE INDEX products_org_id_id_idx
    ON stockflow.products (org_id, id);

CREATE INDEX products_org_active_id_idx
    ON stockflow.products (org_id, id)
    WHERE is_active;

CREATE INDEX categories_org_id_id_idx
    ON stockflow.categories (org_id, id);

-- +goose Down
DROP INDEX stockflow.categories_org_id_id_idx;
DROP INDEX stockflow.products_org_active_id_idx;
DROP INDEX stockflow.products_org_id_id_idx;
