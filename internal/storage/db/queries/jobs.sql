-- name: CreateJob :exec
INSERT INTO jobs (
    experiment_id,
    task_id,
    experiment_model_id,
    mode,
    repeat_index
)
VALUES (
    sqlc.arg(experiment_id),
    sqlc.arg(task_id),
    sqlc.arg(experiment_model_id),
    sqlc.arg(mode),
    sqlc.arg(repeat_index)
)
ON CONFLICT (
    task_id,
    experiment_model_id,
    mode,
    repeat_index
) DO NOTHING;

-- name: ClaimJob :one
UPDATE jobs
SET
    status = 'running',
    attempt_count = attempt_count + 1,
    started_at = CURRENT_TIMESTAMP,
    completed_at = NULL,
    error_message = NULL
WHERE id = (
    SELECT j.id
    FROM jobs AS j
    WHERE j.experiment_id = sqlc.arg(experiment_id)
      AND j.status = 'pending'
    ORDER BY j.id
    LIMIT 1
)
AND status = 'pending'
RETURNING *;

-- name: GetJobExecutionData :one
SELECT
    j.id AS job_id,
    j.experiment_id,
    j.mode,
    j.repeat_index,
    j.attempt_count,

    t.id AS task_id,
    t.question,
    t.variables,
    t.expected_answer,

    em.id AS experiment_model_id,
    em.config AS model_config,
    em.model_digest,

    m.id AS model_id,
    m.name AS model_name,

    p.id AS provider_id,
    p.name AS provider_name

FROM jobs AS j

JOIN tasks AS t
    ON t.id = j.task_id
    AND t.experiment_id = j.experiment_id

JOIN experiment_models AS em
    ON em.id = j.experiment_model_id
    AND em.experiment_id = j.experiment_id

JOIN models AS m
    ON m.id = em.model_id

JOIN providers AS p
    ON p.id = m.provider_id

WHERE j.id = sqlc.arg(job_id);

-- name: CompleteJob :execrows
UPDATE jobs
SET
    status = 'completed',
    completed_at = CURRENT_TIMESTAMP,
    error_message = NULL
WHERE id = sqlc.arg(job_id)
  AND status = 'running'
  AND attempt_count = sqlc.arg(attempt_count);

-- name: FailJob :execrows
UPDATE jobs
SET
    status = 'failed',
    error_message = sqlc.arg(error_message),
    completed_at = CURRENT_TIMESTAMP
WHERE id = sqlc.arg(job_id)
    AND status = 'running'
    AND attempt_count = sqlc.arg(attempt_count);

-- name: InterruptJob :execrows
UPDATE jobs
SET
    status = 'interrupted',
    completed_at = CURRENT_TIMESTAMP
WHERE id = sqlc.arg(job_id)
    AND status = 'running'
    AND attempt_count = sqlc.arg(attempt_count);

-- name: RecoverJobs :execrows
UPDATE jobs
SET
    status = 'pending',
    started_at = NULL,
    completed_at = NULL,
    error_message = NULL
WHERE experiment_id = sqlc.arg(experiment_id)
    AND status IN ('running', 'interrupted');

-- name: RetryFailedJobs :execrows
UPDATE jobs
SET
    status = 'pending',
    error_message = NULL,
    started_at = NULL,
    completed_at = NULL
WHERE experiment_id = sqlc.arg(experiment_id)
    AND status = 'failed'
    AND attempt_count < sqlc.arg(max_attempts);

-- name: GetExperimentProgress :one
SELECT
    COUNT(*) AS total,

    COUNT(CASE WHEN status = 'pending'
        THEN 1 END) AS pending,

    COUNT(CASE WHEN status = 'running'
        THEN 1 END) AS running,

    COUNT(CASE WHEN status = 'completed'
        THEN 1 END) AS completed,

    COUNT(CASE WHEN status = 'failed'
        THEN 1 END) AS failed,

    COUNT(CASE WHEN status = 'interrupted'
        THEN 1 END) AS interrupted,

    COUNT(CASE WHEN status = 'cancelled'
        THEN 1 END) AS cancelled

FROM jobs
WHERE experiment_id = sqlc.arg(experiment_id);
