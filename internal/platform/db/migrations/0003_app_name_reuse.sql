-- +goose Up
-- A deleted application keeps its row for history but frees its name.
alter table applications drop constraint applications_project_id_name_key;
create unique index applications_project_id_name_key on applications (project_id, name) where deleted_at is null;

-- +goose Down
-- Fails if a name was reused, because the old rule cannot hold such data.
drop index applications_project_id_name_key;
alter table applications add constraint applications_project_id_name_key unique (project_id, name);
