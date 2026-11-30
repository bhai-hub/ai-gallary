-- name: CreateUploadReservation :one
INSERT INTO upload_reservations (
    owner_id,
    photo_id,
    cloudinary_public_id,
    expected_filename,
    expected_mime_type,
    reserved_bytes,
    sha256_checksum,
    expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetUploadReservationByPublicID :one
SELECT * FROM upload_reservations
WHERE cloudinary_public_id = $1;

-- name: CompleteUploadReservation :exec
UPDATE upload_reservations
SET status = 'completed', updated_at = NOW()
WHERE id = $1 AND status = 'reserved';

-- name: ExpireStaleUploadReservations :many
UPDATE upload_reservations
SET status = 'expired', updated_at = NOW()
WHERE status = 'reserved' AND expires_at < NOW()
RETURNING *;

-- name: UpsertPhotoFromWebhook :one
INSERT INTO photos (
    id,
    owner_id,
    cloudinary_asset_id,
    cloudinary_public_id,
    cloudinary_delivery_type,
    cloudinary_version,
    original_filename,
    mime_type,
    format,
    file_size_bytes,
    width,
    height,
    exif_metadata,
    camera_make,
    camera_model,
    location_name,
    latitude,
    longitude,
    sha256_checksum,
    processing_status,
    captured_at,
    uploaded_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(owner_id),
    sqlc.arg(cloudinary_asset_id),
    sqlc.arg(cloudinary_public_id),
    sqlc.arg(cloudinary_delivery_type),
    sqlc.arg(cloudinary_version),
    sqlc.arg(original_filename),
    sqlc.arg(mime_type),
    sqlc.arg(format),
    sqlc.arg(file_size_bytes),
    sqlc.arg(width),
    sqlc.arg(height),
    sqlc.arg(exif_metadata),
    sqlc.arg(camera_make),
    sqlc.arg(camera_model),
    sqlc.arg(location_name),
    sqlc.narg(latitude),
    sqlc.narg(longitude),
    sqlc.arg(sha256_checksum),
    sqlc.arg(processing_status),
    sqlc.narg(captured_at),
    NOW()
)
ON CONFLICT (cloudinary_public_id) DO UPDATE SET
    cloudinary_asset_id = EXCLUDED.cloudinary_asset_id,
    cloudinary_version = EXCLUDED.cloudinary_version,
    file_size_bytes = EXCLUDED.file_size_bytes,
    width = EXCLUDED.width,
    height = EXCLUDED.height,
    format = EXCLUDED.format,
    updated_at = NOW()
RETURNING *;

-- name: GetPhotoByID :one
SELECT
    p.*,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM photos p
WHERE p.id = $1 AND p.owner_id = $2;

-- name: GetPhotoByPublicID :one
SELECT * FROM photos
WHERE cloudinary_public_id = $1;

-- name: ListPhotosCursor :many
SELECT
    p.*,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM photos p
WHERE p.owner_id = sqlc.arg(owner_id)
  AND p.deleted_at IS NULL
  AND (sqlc.narg(category)::TEXT IS NULL OR LOWER(p.primary_category) = LOWER(sqlc.narg(category)))
  AND (sqlc.narg(favorites_only)::BOOLEAN IS NULL OR sqlc.narg(favorites_only) = FALSE OR EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
  ))
  AND (sqlc.narg(is_screenshot)::BOOLEAN IS NULL OR p.is_screenshot = sqlc.narg(is_screenshot))
  AND (sqlc.narg(is_document)::BOOLEAN IS NULL OR p.is_document = sqlc.narg(is_document))
  AND (sqlc.narg(has_people)::BOOLEAN IS NULL OR p.has_people = sqlc.narg(has_people))
  AND (sqlc.narg(date_from)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::TIMESTAMPTZ IS NULL OR COALESCE(p.captured_at, p.uploaded_at) <= sqlc.narg(date_to))
  AND (
    sqlc.narg(cursor_time)::TIMESTAMPTZ IS NULL
    OR (p.uploaded_at, p.id) < (sqlc.narg(cursor_time)::TIMESTAMPTZ, sqlc.narg(cursor_id)::UUID)
  )
ORDER BY p.uploaded_at DESC, p.id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListTrashedPhotosCursor :many
SELECT * FROM photos
WHERE owner_id = sqlc.arg(owner_id)
  AND deleted_at IS NOT NULL
  AND (
    sqlc.narg(cursor_time)::TIMESTAMPTZ IS NULL
    OR (deleted_at, id) < (sqlc.narg(cursor_time)::TIMESTAMPTZ, sqlc.narg(cursor_id)::UUID)
  )
ORDER BY deleted_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListLargestPhotos :many
SELECT
    p.*,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM photos p
WHERE p.owner_id = $1 AND p.deleted_at IS NULL
ORDER BY p.file_size_bytes DESC, p.uploaded_at DESC
LIMIT $2;

-- name: UpdatePhotoUserMetadata :one
UPDATE photos
SET
    title = COALESCE(sqlc.narg(title), title),
    short_caption = COALESCE(sqlc.narg(short_caption), short_caption),
    detailed_description = COALESCE(sqlc.narg(detailed_description), detailed_description),
    location_name = COALESCE(sqlc.narg(location_name), location_name),
    captured_at = COALESCE(sqlc.narg(captured_at), captured_at),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id) AND deleted_at IS NULL
RETURNING *;

-- name: UpdatePhotoEditTransform :one
UPDATE photos
SET
    edited_transformation = sqlc.arg(edited_transformation),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id) AND deleted_at IS NULL
RETURNING *;

-- name: UpdatePhotoProcessingStatus :exec
UPDATE photos
SET processing_status = $3, updated_at = NOW()
WHERE id = $1 AND owner_id = $2;

-- name: UpdatePhotoAIResults :one
UPDATE photos
SET
    title = CASE WHEN title = '' THEN sqlc.arg(title) ELSE title END,
    short_caption = sqlc.arg(short_caption),
    detailed_description = sqlc.arg(detailed_description),
    primary_category = sqlc.arg(primary_category),
    scene_description = sqlc.arg(scene_description),
    quality_assessment = sqlc.arg(quality_assessment),
    extracted_text = sqlc.arg(extracted_text),
    dominant_colors = sqlc.arg(dominant_colors),
    detected_objects = sqlc.arg(detected_objects),
    has_people = sqlc.arg(has_people),
    is_screenshot = sqlc.arg(is_screenshot),
    is_document = sqlc.arg(is_document),
    processing_status = 'completed',
    analysis_version = sqlc.arg(analysis_version),
    analyzed_checksum = sqlc.arg(analyzed_checksum),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id)
RETURNING *;

-- name: UpdatePhotoHashes :exec
UPDATE photos
SET
    sha256_checksum = CASE WHEN $3 <> '' THEN $3 ELSE sha256_checksum END,
    phash = COALESCE($4, phash),
    updated_at = NOW()
WHERE id = $1 AND owner_id = $2;

-- name: SoftDeletePhoto :one
UPDATE photos
SET
    deleted_at = NOW(),
    purge_after = sqlc.arg(purge_after),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id) AND deleted_at IS NULL
RETURNING *;

-- name: RestorePhoto :one
UPDATE photos
SET
    deleted_at = NULL,
    purge_after = NULL,
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id) AND deleted_at IS NOT NULL
RETURNING *;

-- name: DeletePhotoPermanent :one
DELETE FROM photos
WHERE id = $1 AND owner_id = $2
RETURNING *;

-- name: ListExpiredTrashPhotos :many
SELECT * FROM photos
WHERE deleted_at IS NOT NULL AND purge_after IS NOT NULL AND purge_after <= NOW()
ORDER BY purge_after ASC
LIMIT $1;

-- name: ListAllTrashedPhotosByOwner :many
SELECT * FROM photos
WHERE owner_id = $1 AND deleted_at IS NOT NULL;

-- name: FindExistingAnalyzedByChecksum :one
SELECT * FROM photos
WHERE owner_id = $1
  AND sha256_checksum = $2
  AND sha256_checksum <> ''
  AND processing_status = 'completed'
  AND id <> $3
  AND deleted_at IS NULL
ORDER BY updated_at DESC
LIMIT 1;

-- name: ListPhotosWithHashesByOwner :many
SELECT * FROM photos
WHERE owner_id = $1 AND deleted_at IS NULL
ORDER BY uploaded_at DESC;

-- name: UpsertFavorite :exec
INSERT INTO favorites (user_id, photo_id)
VALUES ($1, $2)
ON CONFLICT (user_id, photo_id) DO NOTHING;

-- name: DeleteFavorite :exec
DELETE FROM favorites
WHERE user_id = $1 AND photo_id = $2;

-- name: UpsertTag :one
INSERT INTO tags (name)
VALUES (LOWER(TRIM($1)))
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING *;

-- name: ClearPhotoAITags :exec
DELETE FROM photo_tags
WHERE photo_id = $1 AND source = 'ai';

-- name: AttachPhotoTag :exec
INSERT INTO photo_tags (photo_id, tag_id, source, confidence)
VALUES ($1, $2, $3, $4)
ON CONFLICT (photo_id, tag_id) DO UPDATE SET confidence = EXCLUDED.confidence;

-- name: ListPhotoTags :many
SELECT t.id, t.name, pt.source, pt.confidence
FROM photo_tags pt
JOIN tags t ON t.id = pt.tag_id
WHERE pt.photo_id = $1
ORDER BY pt.confidence DESC, t.name ASC;

-- name: ListCategoriesWithCounts :many
SELECT
    c.id,
    c.slug,
    c.name,
    c.description,
    COUNT(p.id)::INT AS photo_count
FROM categories c
LEFT JOIN photos p
    ON LOWER(p.primary_category) = LOWER(c.name)
    AND p.owner_id = $1
    AND p.deleted_at IS NULL
GROUP BY c.id, c.slug, c.name, c.description
ORDER BY photo_count DESC, c.name ASC;

-- name: AttachPhotoCategory :exec
INSERT INTO photo_categories (photo_id, category_id, is_primary, confidence)
SELECT $1, id, $3, $4 FROM categories WHERE LOWER(name) = LOWER($2)
ON CONFLICT (photo_id, category_id) DO UPDATE SET
    is_primary = EXCLUDED.is_primary,
    confidence = EXCLUDED.confidence;

-- name: ListPlacesSummary :many
SELECT
    location_name,
    COUNT(*)::INT AS photo_count,
    MAX(uploaded_at) AS latest_at,
    ((ARRAY_AGG(id ORDER BY uploaded_at DESC))[1])::UUID AS cover_photo_id
FROM photos
WHERE owner_id = $1 AND deleted_at IS NULL AND location_name <> ''
GROUP BY location_name
ORDER BY photo_count DESC, latest_at DESC;
