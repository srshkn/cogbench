-- name: CreateJobResult :one
INSERT INTO job_results (
    job_id,
    raw_response,
    parsed_response,
    input_tokens,
    output_tokens,
    latency_ms,
    is_correct,
    score
)
VALUES (
    sqlc.arg(job_id),
    sqlc.arg(raw_response),
    sqlc.narg(parsed_response),
    sqlc.narg(input_tokens),
    sqlc.narg(output_tokens),
    sqlc.narg(latency_ms),
    sqlc.narg(is_correct),
    sqlc.narg(score)
)
RETURNING id;

-- name: GetJobResult :one
SELECT *
FROM job_results
WHERE job_id = sqlc.arg(job_id);
