-- name: UpsertPhotoEmbedding :exec
INSERT INTO photo_embeddings (photo_id, owner_id, embedding, model_name, source_checksum)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (photo_id) DO UPDATE SET
    embedding = EXCLUDED.embedding,
    model_name = EXCLUDED.model_name,
    source_checksum = EXCLUDED.source_checksum,
    updated_at = NOW();

-- name: SearchPhotosVector :many
SELECT
    p.*,
    (1.0 - (pe.embedding <=> sqlc.arg(query_embedding)::vector))::DOUBLE PRECISION AS similarity,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM photo_embeddings pe
JOIN photos p ON p.id = pe.photo_id
WHERE pe.owner_id = sqlc.arg(owner_id)
  AND p.owner_id = sqlc.arg(owner_id)
  AND p.deleted_at IS NULL
  AND (1.0 - (pe.embedding <=> sqlc.arg(query_embedding)::vector)) >= sqlc.arg(min_similarity)::DOUBLE PRECISION
  AND (sqlc.narg(category)::TEXT IS NULL OR LOWER(p.primary_category) = LOWER(sqlc.narg(category)))
  AND (sqlc.narg(album_id)::UUID IS NULL OR EXISTS (
        SELECT 1 FROM album_photos ap WHERE ap.album_id = sqlc.narg(album_id) AND ap.photo_id = p.id
  ))
  AND (sqlc.narg(location_q)::TEXT IS NULL OR p.location_name ILIKE '%' || sqlc.narg(location_q) || '%')
  AND (sqlc.narg(date_from)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) <= sqlc.narg(date_to))
ORDER BY pe.embedding <=> sqlc.arg(query_embedding)::vector ASC
LIMIT sqlc.arg(result_limit);

-- name: SearchPhotosFullText :many
SELECT
    p.*,
    ts_rank_cd(p.search_tsv, websearch_to_tsquery('english', sqlc.arg(query_text)))::DOUBLE PRECISION AS fts_rank,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM photos p
WHERE p.owner_id = sqlc.arg(owner_id)
  AND p.deleted_at IS NULL
  AND (
    p.search_tsv @@ websearch_to_tsquery('english', sqlc.arg(query_text))
    OR EXISTS (
        SELECT 1
        FROM photo_tags pt
        JOIN tags t ON t.id = pt.tag_id
        WHERE pt.photo_id = p.id AND t.name ILIKE '%' || sqlc.arg(query_text) || '%'
    )
    OR p.original_filename ILIKE '%' || sqlc.arg(query_text) || '%'
  )
  AND (sqlc.narg(category)::TEXT IS NULL OR LOWER(p.primary_category) = LOWER(sqlc.narg(category)))
  AND (sqlc.narg(album_id)::UUID IS NULL OR EXISTS (
        SELECT 1 FROM album_photos ap WHERE ap.album_id = sqlc.narg(album_id) AND ap.photo_id = p.id
  ))
  AND (sqlc.narg(location_q)::TEXT IS NULL OR p.location_name ILIKE '%' || sqlc.narg(location_q) || '%')
  AND (sqlc.narg(date_from)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) <= sqlc.narg(date_to))
ORDER BY fts_rank DESC, p.uploaded_at DESC
LIMIT sqlc.arg(result_limit);

-- name: FindRelatedByEmbedding :many
SELECT
    p2.*,
    (1.0 - (pe1.embedding <=> pe2.embedding))::DOUBLE PRECISION AS similarity
FROM photo_embeddings pe1
JOIN photo_embeddings pe2 ON pe2.owner_id = pe1.owner_id AND pe2.photo_id <> pe1.photo_id
JOIN photos p2 ON p2.id = pe2.photo_id AND p2.deleted_at IS NULL
WHERE pe1.photo_id = $1 AND pe1.owner_id = $2
  AND (1.0 - (pe1.embedding <=> pe2.embedding)) >= $3
ORDER BY pe1.embedding <=> pe2.embedding ASC
LIMIT $4;
