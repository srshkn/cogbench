-- name: CreateTask :one
INSERT INTO tasks (
    experiment_id,
    variant_index,
    question,
    variables,
    expected_answer
)
VALUES (
    sqlc.arg(experiment_id),
    sqlc.arg(variant_index),
    sqlc.arg(question),
    sqlc.arg(variables),
    sqlc.narg(expected_answer)
)
RETURNING id;
