-- name: CreateExperimentModel :one
INSERT INTO experiment_models (
    experiment_id,
    model_id,
    config,
    model_digest
)
VALUES (
    sqlc.arg(experiment_id),
    sqlc.arg(model_id),
    sqlc.arg(config),
    sqlc.narg(model_digest)
)
RETURNING id;
