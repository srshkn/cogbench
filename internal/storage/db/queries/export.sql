-- name: ListExperimentExport :many
SELECT
    e.id AS experiment_id,
    e.name AS experiment,
    e.created_at AS experiment_created_at,
    p.name AS provider,
    m.name AS model,
    mf.name AS model_family,
    em.model_digest,
    em.config AS model_config,
    t.id AS task_id,
    t.variant_index,
    t.question,
    t.variables,
    t.expected_answer,
    j.id AS job_id,
    j.mode,
    j.repeat_index,
    j.status,
    j.attempt_count,
    j.error_message,
    r.raw_response,
    r.parsed_response,
    r.latency_ms,
    r.input_tokens,
    r.output_tokens,
    r.is_correct,
    r.score
FROM experiments AS e
LEFT JOIN jobs AS j ON j.experiment_id = e.id
LEFT JOIN tasks AS t ON t.id = j.task_id AND t.experiment_id = e.id
LEFT JOIN experiment_models AS em ON em.id = j.experiment_model_id AND em.experiment_id = e.id
LEFT JOIN models AS m ON m.id = em.model_id
LEFT JOIN providers AS p ON p.id = m.provider_id
LEFT JOIN model_families AS mf ON mf.id = m.family_id
LEFT JOIN job_results AS r ON r.job_id = j.id
ORDER BY e.id, t.variant_index, m.name, j.mode, j.repeat_index, j.id;
