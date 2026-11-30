-- name: CreateSharedLink :one
INSERT INTO shared_links (
    owner_id,
    album_id,
    token_hash,
    share_type,
    title,
    recipient_email,
    password_hash,
    allow_download,
    expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: AttachSharedLinkPhoto :exec
INSERT INTO shared_link_photos (shared_link_id, photo_id)
SELECT sl.id, p.id
FROM shared_links sl
JOIN photos p ON p.id = $3 AND p.owner_id = $2 AND p.deleted_at IS NULL
WHERE sl.id = $1 AND sl.owner_id = $2
ON CONFLICT (shared_link_id, photo_id) DO NOTHING;

-- name: GetSharedLinkByTokenHash :one
SELECT * FROM shared_links
WHERE token_hash = $1;

-- name: GetSharedLinkByID :one
SELECT * FROM shared_links
WHERE id = $1 AND owner_id = $2;

-- name: ListSharedLinksByOwner :many
SELECT
    sl.*,
    (
        SELECT COUNT(*)::INT
        FROM shared_link_photos slp
        WHERE slp.shared_link_id = sl.id
    ) AS photo_count
FROM shared_links sl
WHERE sl.owner_id = $1
ORDER BY sl.created_at DESC;

-- name: IncrementSharedLinkAccess :exec
UPDATE shared_links
SET access_count = access_count + 1, last_accessed_at = NOW(), updated_at = NOW()
WHERE id = $1;

-- name: RevokeSharedLink :one
UPDATE shared_links
SET revoked_at = COALESCE(revoked_at, NOW()), updated_at = NOW()
WHERE id = $1 AND owner_id = $2
RETURNING *;

-- name: ListSharedLinkPhotos :many
SELECT p.*
FROM photos p
WHERE p.deleted_at IS NULL
  AND (
    EXISTS (SELECT 1 FROM shared_link_photos slp WHERE slp.shared_link_id = $1 AND slp.photo_id = p.id)
    OR EXISTS (
        SELECT 1
        FROM shared_links sl
        JOIN album_photos ap ON ap.album_id = sl.album_id
        WHERE sl.id = $1 AND sl.album_id IS NOT NULL AND ap.photo_id = p.id
    )
  )
ORDER BY p.uploaded_at DESC;
