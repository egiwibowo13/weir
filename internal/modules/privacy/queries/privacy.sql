-- name: ListDetectorOverrides :many
select * from detector_overrides order by detector_id;

-- name: UpsertDetectorOverride :exec
insert into detector_overrides (detector_id, enabled, data_class) values ($1, $2, $3)
on conflict (detector_id) do update set enabled = excluded.enabled, data_class = excluded.data_class;

-- name: ListCustomDetectors :many
select * from custom_detectors order by detector_id;

-- name: CreateCustomDetector :one
insert into custom_detectors (id, detector_id, name, kind, pattern, words, data_class, enabled)
values ($1, $2, $3, $4, $5, $6, $7, $8)
returning *;

-- name: PatchDetectorOverride :one
-- Changes only the fields that are asked for and keeps the others.
insert into detector_overrides (detector_id, enabled, data_class)
values (
  @detector_id,
  case when @set_enabled::boolean then @enabled::boolean else true end,
  case when @set_class::boolean then sqlc.narg(data_class)::data_class else null end
)
on conflict (detector_id) do update set
  enabled = case when @set_enabled::boolean then excluded.enabled else detector_overrides.enabled end,
  data_class = case when @set_class::boolean then excluded.data_class else detector_overrides.data_class end
returning *;

-- name: PatchCustomDetector :one
update custom_detectors set
  enabled = case when @set_enabled::boolean then @enabled::boolean else enabled end,
  data_class = case when @set_class::boolean then sqlc.narg(data_class)::data_class else data_class end
where detector_id = @detector_id
returning *;

-- name: DeleteCustomDetector :one
delete from custom_detectors where id = $1 returning detector_id;
