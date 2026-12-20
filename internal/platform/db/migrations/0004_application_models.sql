-- +goose Up
-- The models an application may use. A model can serve many applications and
-- an application can use many models. The models of its default route count as
-- well, so nothing is copied here for them.
create table application_models (
  application_id uuid not null references applications(id) on delete cascade,
  model_id       uuid not null references models(id) on delete cascade,
  created_at     timestamptz not null default now(),
  primary key (application_id, model_id)
);
create index application_models_model_id on application_models (model_id);

-- +goose Down
drop table application_models;
