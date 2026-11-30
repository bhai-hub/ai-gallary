-- name: CreatePerson :one
INSERT INTO people (owner_id, name, cover_photo_id)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListPeopleByOwner :many
SELECT
    pe.*,
    COUNT(f.id)::INT AS face_count
FROM people pe
LEFT JOIN faces f ON f.person_id = pe.id
WHERE pe.owner_id = $1 AND pe.is_hidden = FALSE
GROUP BY pe.id
ORDER BY face_count DESC, pe.name ASC;

-- name: GetPersonByID :one
SELECT * FROM people
WHERE id = $1 AND owner_id = $2;

-- name: RenamePerson :one
UPDATE people
SET name = $3, updated_at = NOW()
WHERE id = $1 AND owner_id = $2
RETURNING *;

-- name: ReassignPersonFaces :exec
UPDATE faces
SET person_id = $3
WHERE owner_id = $1 AND person_id = $2;

-- name: DeletePerson :exec
DELETE FROM people
WHERE id = $1 AND owner_id = $2;

-- name: DetachFaceFromPerson :exec
UPDATE faces
SET person_id = NULL
WHERE id = $1 AND owner_id = $2;

-- name: ListFacesByPerson :many
SELECT f.*, p.cloudinary_public_id, p.cloudinary_delivery_type, p.cloudinary_version, p.original_filename
FROM faces f
JOIN photos p ON p.id = f.photo_id AND p.deleted_at IS NULL
WHERE f.owner_id = $1 AND f.person_id = $2
ORDER BY p.uploaded_at DESC;

-- name: DeleteAllBiometricsByOwner :exec
DELETE FROM faces WHERE owner_id = $1;

-- name: DeleteAllPeopleByOwner :exec
DELETE FROM people WHERE owner_id = $1;
