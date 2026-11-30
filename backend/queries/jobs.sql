-- name: EnqueueProcessingJob :one
INSERT INTO processing_jobs (
    owner_id,
    photo_id,
    job_type,
    status,
    priority,
    max_attempts,
    payload,
    idempotency_key,
    next_run_at
) VALUES (
    $1, $2, $3, 'pending', $4, $5, $6, $7, $8
)
ON CONFLICT (idempotency_key) DO UPDATE SET
    updated_at = processing_jobs.updated_at
RETURNING *;

-- name: ClaimNextProcessingJobs :many
WITH candidate AS (
    SELECT id
    FROM processing_jobs
    WHERE status IN ('pending', 'failed')
      AND attempts < max_attempts
      AND next_run_at <= NOW()
    ORDER BY priority DESC, next_run_at ASC, created_at ASC
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE processing_jobs pj
SET
    status = 'processing',
    locked_by = $2,
    locked_at = NOW(),
    attempts = pj.attempts + 1,
    updated_at = NOW()
FROM candidate
WHERE pj.id = candidate.id
RETURNING pj.*;

-- name: CompleteProcessingJob :exec
UPDATE processing_jobs
SET
    status = 'completed',
    completed_at = NOW(),
    locked_at = NULL,
    locked_by = '',
    last_error = '',
    updated_at = NOW()
WHERE id = $1;

-- name: FailProcessingJob :exec
UPDATE processing_jobs
SET
    status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
    next_run_at = $2,
    locked_at = NULL,
    locked_by = '',
    last_error = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: RecoverStaleProcessingJobs :many
UPDATE processing_jobs
SET
    status = 'pending',
    locked_at = NULL,
    locked_by = '',
    next_run_at = NOW(),
    last_error = 'recovered stale worker lease',
    updated_at = NOW()
WHERE status = 'processing'
  AND locked_at < $1
RETURNING *;

-- name: ListJobsByOwner :many
SELECT * FROM processing_jobs
WHERE owner_id = $1
ORDER BY created_at DESC
LIMIT $2;

-- name: RetryJobByOwner :one
UPDATE processing_jobs
SET
    status = 'pending',
    attempts = 0,
    next_run_at = NOW(),
    last_error = '',
    updated_at = NOW()
WHERE id = $1 AND owner_id = $2
RETURNING *;
