-- +goose Up
-- Entities removed from weir.yaml are kept for history and marked inactive.
alter table providers add column enabled boolean not null default true;
alter table routes add column enabled boolean not null default true;

-- +goose Down
alter table routes drop column enabled;
alter table providers drop column enabled;
