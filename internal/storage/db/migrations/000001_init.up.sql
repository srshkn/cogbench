CREATE TABLE providers (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE model_families (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE models (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    provider_id INTEGER NOT NULL,
    family_id INTEGER,

    FOREIGN KEY (provider_id) REFERENCES providers(id),
    FOREIGN KEY (family_id) REFERENCES model_families(id),

    UNIQUE (name, provider_id)
);

CREATE TABLE experiments (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    schema_version TEXT NOT NULL,
    engine_version TEXT NOT NULL,

    repeat_count INTEGER NOT NULL CHECK (repeat_count > 0),
    config_snapshot TEXT NOT NULL,

    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN (
            'pending',
            'running',
            'completed',
            'failed',
            'interrupted',
            'cancelled'
        )),

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at TEXT,
    completed_at TEXT
);

CREATE TABLE experiment_models (
    id INTEGER PRIMARY KEY,
    experiment_id INTEGER NOT NULL,
    model_id INTEGER NOT NULL,

    config TEXT NOT NULL,
    model_digest TEXT,

    FOREIGN KEY (experiment_id) REFERENCES experiments(id),
    FOREIGN KEY (model_id) REFERENCES models(id),

    UNIQUE (experiment_id, id)
);

CREATE TABLE tasks (
    id INTEGER PRIMARY KEY,
    experiment_id INTEGER NOT NULL,

    variant_index INTEGER NOT NULL,

    question TEXT NOT NULL,
    variables TEXT NOT NULL,

    expected_answer TEXT,

    FOREIGN KEY (experiment_id) REFERENCES experiments(id),

    UNIQUE (experiment_id, variant_index),
    UNIQUE (experiment_id, id)
);

CREATE TABLE jobs (
    id INTEGER PRIMARY KEY,

    experiment_id INTEGER NOT NULL,
    task_id INTEGER NOT NULL,
    experiment_model_id INTEGER NOT NULL,

    mode TEXT NOT NULL
        CHECK (mode IN ('direct', 'cot', 'debate')),

    repeat_index INTEGER NOT NULL
        CHECK (repeat_index >= 0),

    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN (
            'pending',
            'running',
            'completed',
            'failed',
            'interrupted',
            'cancelled'
        )),

    attempt_count INTEGER NOT NULL DEFAULT 0,
    error_message TEXT,

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at TEXT,
    completed_at TEXT,

    FOREIGN KEY (experiment_id)
        REFERENCES experiments(id),

    FOREIGN KEY (experiment_id, task_id)
        REFERENCES tasks(experiment_id, id),

    FOREIGN KEY (experiment_id, experiment_model_id)
        REFERENCES experiment_models(experiment_id, id),

    UNIQUE (task_id, experiment_model_id, mode, repeat_index)
);

CREATE TABLE job_results (
    id INTEGER PRIMARY KEY,
    job_id INTEGER NOT NULL UNIQUE,

    raw_response TEXT NOT NULL,
    parsed_response TEXT,

    input_tokens INTEGER,
    output_tokens INTEGER,
    latency_ms INTEGER,

    is_correct INTEGER CHECK (is_correct IN (0, 1)),
    score REAL,

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (job_id) REFERENCES jobs(id)
);
