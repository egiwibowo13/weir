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
