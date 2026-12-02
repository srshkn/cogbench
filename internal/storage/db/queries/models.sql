-- name: CreateModel :one
INSERT INTO models (
    name,
    provider_id,
    family_id
)
VALUES (
    sqlc.arg(name),
    sqlc.arg(provider_id),
    sqlc.narg(family_id)
)
ON CONFLICT (name, provider_id) DO UPDATE SET name = excluded.name
RETURNING id;

-- name: GetModelID :one
SELECT id FROM models
WHERE name = sqlc.arg(name)
  AND provider_id = sqlc.arg(provider_id);
