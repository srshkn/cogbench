-- name: CreateExperiment :one
INSERT INTO experiments (
    name,
    schema_version,
    engine_version,
    repeat_count,
    config_snapshot
)
VALUES (
    sqlc.arg(name),
    sqlc.arg(schema_version),
    sqlc.arg(engine_version),
    sqlc.arg(repeat_count),
    sqlc.arg(config_snapshot)
)
RETURNING id;


-- name: StartExperiment :execrows
UPDATE experiments
SET
    status = 'running',
    started_at = COALESCE(
        started_at,
        CURRENT_TIMESTAMP
    ),
    completed_at = NULL
WHERE id = sqlc.arg(experiment_id)
  AND status IN ('pending', 'interrupted');

-- name: InterruptExperiment :execrows
UPDATE experiments
SET status = 'interrupted'
WHERE id = sqlc.arg(experiment_id)
AND status = 'running';

-- name: FinishExperiment :execrows
UPDATE experiments
SET
    status = CASE
        WHEN EXISTS (
            SELECT 1
            FROM jobs AS j
            WHERE j.experiment_id = sqlc.arg(experiment_id)
              AND j.status = 'failed'
        ) THEN 'failed'
        ELSE 'completed'
    END,
    completed_at = CURRENT_TIMESTAMP

WHERE id = sqlc.arg(experiment_id)
  AND status = 'running'

  AND EXISTS (
      SELECT 1
      FROM jobs
      WHERE experiment_id = sqlc.arg(experiment_id)
  )

  AND NOT EXISTS (
      SELECT 1
      FROM jobs
      WHERE experiment_id = sqlc.arg(experiment_id)
        AND status NOT IN ('completed', 'failed')
  );
