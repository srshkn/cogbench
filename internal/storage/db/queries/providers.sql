-- name: CreateProvider :one
INSERT INTO providers (name)
VALUES (sqlc.arg(name))
ON CONFLICT (name) DO UPDATE SET name = excluded.name
RETURNING id;


-- name: GetProviderID :one
SELECT id FROM providers
WHERE name = sqlc.arg(name);
