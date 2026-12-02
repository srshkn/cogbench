-- name: CreateModelFamily :one
INSERT INTO model_families (name)
VALUES (sqlc.arg(name))
ON CONFLICT (name) DO UPDATE SET name = excluded.name
RETURNING id;

-- name: GetModelFamilyID :one
SELECT id FROM model_families
WHERE name = sqlc.arg(name);
