-- name: CreateAlbum :one
INSERT INTO albums (
    owner_id, title, description, cover_photo_id, is_smart, smart_status, rule_json
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetAlbumByID :one
SELECT
    a.*,
    (SELECT COUNT(*)::INT FROM album_photos ap JOIN photos p ON p.id = ap.photo_id WHERE ap.album_id = a.id AND p.deleted_at IS NULL) AS photo_count
FROM albums a
WHERE a.id = $1 AND a.owner_id = $2;

-- name: ListAlbumsByOwner :many
SELECT
    a.*,
    (SELECT COUNT(*)::INT FROM album_photos ap JOIN photos p ON p.id = ap.photo_id WHERE ap.album_id = a.id AND p.deleted_at IS NULL) AS photo_count,
    COALESCE(
        a.cover_photo_id,
        (SELECT ap.photo_id FROM album_photos ap JOIN photos p ON p.id = ap.photo_id WHERE ap.album_id = a.id AND p.deleted_at IS NULL ORDER BY ap.added_at DESC LIMIT 1)
    ) AS effective_cover_photo_id
FROM albums a
WHERE a.owner_id = sqlc.arg(owner_id)
  AND (sqlc.narg(is_smart)::BOOLEAN IS NULL OR a.is_smart = sqlc.narg(is_smart))
  AND (sqlc.narg(smart_status)::TEXT IS NULL OR a.smart_status = sqlc.narg(smart_status))
  AND (sqlc.narg(search_q)::TEXT IS NULL OR a.title ILIKE '%' || sqlc.narg(search_q) || '%')
ORDER BY a.updated_at DESC;

-- name: UpdateAlbum :one
UPDATE albums
SET
    title = COALESCE(sqlc.narg(title), title),
    description = COALESCE(sqlc.narg(description), description),
    cover_photo_id = COALESCE(sqlc.narg(cover_photo_id), cover_photo_id),
    smart_status = COALESCE(sqlc.narg(smart_status), smart_status),
    rule_json = COALESCE(sqlc.narg(rule_json), rule_json),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id)
RETURNING *;

-- name: DeleteAlbum :exec
DELETE FROM albums
WHERE id = $1 AND owner_id = $2;

-- name: AddPhotoToAlbum :exec
INSERT INTO album_photos (album_id, photo_id)
SELECT a.id, p.id
FROM albums a
JOIN photos p ON p.id = $3 AND p.owner_id = $2 AND p.deleted_at IS NULL
WHERE a.id = $1 AND a.owner_id = $2
ON CONFLICT (album_id, photo_id) DO NOTHING;

-- name: RemovePhotoFromAlbum :exec
DELETE FROM album_photos ap
USING albums a
WHERE ap.album_id = a.id
  AND a.id = $1
  AND a.owner_id = $2
  AND ap.photo_id = $3;

-- name: ListAlbumPhotosCursor :many
SELECT
    p.*,
    EXISTS (
        SELECT 1 FROM favorites f WHERE f.user_id = p.owner_id AND f.photo_id = p.id
    ) AS is_favorite
FROM album_photos ap
JOIN albums a ON a.id = ap.album_id
JOIN photos p ON p.id = ap.photo_id
WHERE a.id = sqlc.arg(album_id)
  AND a.owner_id = sqlc.arg(owner_id)
  AND p.deleted_at IS NULL
  AND (
    sqlc.narg(cursor_time)::TIMESTAMPTZ IS NULL
    OR (p.uploaded_at, p.id) < (sqlc.narg(cursor_time)::TIMESTAMPTZ, sqlc.narg(cursor_id)::UUID)
  )
ORDER BY p.uploaded_at DESC, p.id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListPhotoAlbums :many
SELECT a.*
FROM albums a
JOIN album_photos ap ON ap.album_id = a.id
WHERE ap.photo_id = $1 AND a.owner_id = $2
ORDER BY a.title ASC;
