-- name: UpsertUserByFirebaseUID :one
INSERT INTO users (
    firebase_uid,
    email,
    email_verified,
    display_name,
    avatar_url,
    auth_provider
) VALUES (
    sqlc.arg(firebase_uid),
    sqlc.arg(email),
    sqlc.arg(email_verified),
    sqlc.arg(display_name),
    sqlc.arg(avatar_url),
    sqlc.arg(auth_provider)
)
ON CONFLICT (firebase_uid) DO UPDATE SET
    email = EXCLUDED.email,
    email_verified = EXCLUDED.email_verified,
    display_name = CASE WHEN users.display_name = '' THEN EXCLUDED.display_name ELSE users.display_name END,
    avatar_url = CASE WHEN users.avatar_url = '' THEN EXCLUDED.avatar_url ELSE users.avatar_url END,
    updated_at = NOW()
RETURNING *;

-- name: GetUserByFirebaseUID :one
SELECT * FROM users
WHERE firebase_uid = $1 AND deleted_at IS NULL;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateUserProfile :one
UPDATE users
SET
    display_name = COALESCE(sqlc.narg(display_name), display_name),
    avatar_url = COALESCE(sqlc.narg(avatar_url), avatar_url),
    updated_at = NOW()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: CompleteUserOnboarding :one
UPDATE users
SET
    onboarded_at = COALESCE(onboarded_at, NOW()),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteUser :exec
UPDATE users
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1;

-- name: EnsureUserSettings :one
INSERT INTO user_settings (user_id)
VALUES ($1)
ON CONFLICT (user_id) DO UPDATE SET user_id = EXCLUDED.user_id
RETURNING *;

-- name: GetUserSettings :one
SELECT * FROM user_settings
WHERE user_id = $1;

-- name: UpdateUserSettings :one
UPDATE user_settings
SET
    ai_analysis_enabled = COALESCE(sqlc.narg(ai_analysis_enabled), ai_analysis_enabled),
    face_grouping_consent = COALESCE(sqlc.narg(face_grouping_consent), face_grouping_consent),
    auto_smart_albums = COALESCE(sqlc.narg(auto_smart_albums), auto_smart_albums),
    email_notifications = COALESCE(sqlc.narg(email_notifications), email_notifications),
    upload_notifications = COALESCE(sqlc.narg(upload_notifications), upload_notifications),
    theme = COALESCE(sqlc.narg(theme), theme),
    default_gallery_view = COALESCE(sqlc.narg(default_gallery_view), default_gallery_view),
    trash_retention_days = COALESCE(sqlc.narg(trash_retention_days), trash_retention_days),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id)
RETURNING *;

-- name: EnsureStorageUsage :one
INSERT INTO storage_usage (user_id, quota_bytes)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET user_id = EXCLUDED.user_id
RETURNING *;

-- name: GetStorageUsage :one
SELECT * FROM storage_usage
WHERE user_id = $1;

-- name: ReserveStorageBytes :one
UPDATE storage_usage
SET
    reserved_bytes = reserved_bytes + sqlc.arg(bytes),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id)
  AND (used_bytes + reserved_bytes + sqlc.arg(bytes)) <= quota_bytes
RETURNING *;

-- name: ReleaseReservedBytes :exec
UPDATE storage_usage
SET
    reserved_bytes = GREATEST(0, reserved_bytes - sqlc.arg(bytes)),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: CommitUploadedBytes :exec
UPDATE storage_usage
SET
    reserved_bytes = GREATEST(0, reserved_bytes - sqlc.arg(reserved_bytes)),
    used_bytes = used_bytes + sqlc.arg(actual_bytes),
    photo_count = photo_count + 1,
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: MoveUsedToTrashedBytes :exec
UPDATE storage_usage
SET
    used_bytes = GREATEST(0, used_bytes - sqlc.arg(bytes)),
    trashed_bytes = trashed_bytes + sqlc.arg(bytes),
    photo_count = GREATEST(0, photo_count - 1),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: RestoreTrashedToUsedBytes :exec
UPDATE storage_usage
SET
    trashed_bytes = GREATEST(0, trashed_bytes - sqlc.arg(bytes)),
    used_bytes = used_bytes + sqlc.arg(bytes),
    photo_count = photo_count + 1,
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: PurgeTrashedBytes :exec
UPDATE storage_usage
SET
    trashed_bytes = GREATEST(0, trashed_bytes - sqlc.arg(bytes)),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: PurgeActiveBytes :exec
UPDATE storage_usage
SET
    used_bytes = GREATEST(0, used_bytes - sqlc.arg(bytes)),
    photo_count = GREATEST(0, photo_count - 1),
    updated_at = NOW()
WHERE user_id = sqlc.arg(user_id);

-- name: RecalculateStorageUsage :one
UPDATE storage_usage su
SET
    used_bytes = COALESCE((
        SELECT SUM(file_size_bytes)::BIGINT FROM photos p WHERE p.owner_id = su.user_id AND p.deleted_at IS NULL
    ), 0),
    trashed_bytes = COALESCE((
        SELECT SUM(file_size_bytes)::BIGINT FROM photos p WHERE p.owner_id = su.user_id AND p.deleted_at IS NOT NULL
    ), 0),
    reserved_bytes = COALESCE((
        SELECT SUM(reserved_bytes)::BIGINT FROM upload_reservations r WHERE r.owner_id = su.user_id AND r.status = 'reserved' AND r.expires_at > NOW()
    ), 0),
    photo_count = COALESCE((
        SELECT COUNT(*)::INT FROM photos p WHERE p.owner_id = su.user_id AND p.deleted_at IS NULL
    ), 0),
    updated_at = NOW()
WHERE su.user_id = $1
RETURNING *;

-- name: InsertAuditLog :exec
INSERT INTO audit_logs (
    user_id, action, resource_type, resource_id, ip_address, user_agent, metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
);

-- name: CreateNotification :one
INSERT INTO notifications (user_id, type, title, message, metadata)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListNotificationsByUser :many
SELECT * FROM notifications
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2;

-- name: MarkNotificationRead :exec
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE id = $1 AND user_id = $2;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET read_at = NOW()
WHERE user_id = $1 AND read_at IS NULL;
