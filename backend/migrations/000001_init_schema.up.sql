-- AI Gallery initial relational + pgvector schema

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Users
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    firebase_uid TEXT NOT NULL UNIQUE,
    email TEXT NOT NULL,
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    display_name TEXT NOT NULL DEFAULT '',
    avatar_url TEXT NOT NULL DEFAULT '',
    auth_provider TEXT NOT NULL DEFAULT 'password',
    role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    onboarded_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_users_email_active ON users (LOWER(email)) WHERE deleted_at IS NULL;

-- 2. User Settings (Consent, Privacy, Preferences)
CREATE TABLE user_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    ai_analysis_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    face_grouping_consent BOOLEAN NOT NULL DEFAULT FALSE,
    auto_smart_albums BOOLEAN NOT NULL DEFAULT TRUE,
    email_notifications BOOLEAN NOT NULL DEFAULT TRUE,
    upload_notifications BOOLEAN NOT NULL DEFAULT TRUE,
    theme TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    default_gallery_view TEXT NOT NULL DEFAULT 'masonry' CHECK (default_gallery_view IN ('masonry', 'grid', 'list')),
    trash_retention_days INT NOT NULL DEFAULT 30 CHECK (trash_retention_days BETWEEN 1 AND 365),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Storage Usage
CREATE TABLE storage_usage (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    used_bytes BIGINT NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    reserved_bytes BIGINT NOT NULL DEFAULT 0 CHECK (reserved_bytes >= 0),
    trashed_bytes BIGINT NOT NULL DEFAULT 0 CHECK (trashed_bytes >= 0),
    quota_bytes BIGINT NOT NULL DEFAULT 1073741824 CHECK (quota_bytes > 0),
    photo_count INT NOT NULL DEFAULT 0 CHECK (photo_count >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Photos
CREATE TABLE photos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    cloudinary_asset_id TEXT NOT NULL UNIQUE,
    cloudinary_public_id TEXT NOT NULL UNIQUE,
    cloudinary_delivery_type TEXT NOT NULL DEFAULT 'authenticated',
    cloudinary_version BIGINT NOT NULL DEFAULT 1,
    original_filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    format TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL CHECK (file_size_bytes >= 0),
    width INT NOT NULL DEFAULT 0,
    height INT NOT NULL DEFAULT 0,
    title TEXT NOT NULL DEFAULT '',
    short_caption TEXT NOT NULL DEFAULT '',
    detailed_description TEXT NOT NULL DEFAULT '',
    primary_category TEXT NOT NULL DEFAULT 'Other',
    scene_description TEXT NOT NULL DEFAULT '',
    quality_assessment TEXT NOT NULL DEFAULT '',
    extracted_text TEXT NOT NULL DEFAULT '',
    dominant_colors JSONB NOT NULL DEFAULT '[]'::jsonb,
    detected_objects JSONB NOT NULL DEFAULT '[]'::jsonb,
    exif_metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    camera_make TEXT NOT NULL DEFAULT '',
    camera_model TEXT NOT NULL DEFAULT '',
    location_name TEXT NOT NULL DEFAULT '',
    latitude DOUBLE PRECISION,
    longitude DOUBLE PRECISION,
    sha256_checksum TEXT NOT NULL DEFAULT '',
    phash BIGINT,
    has_people BOOLEAN NOT NULL DEFAULT FALSE,
    is_screenshot BOOLEAN NOT NULL DEFAULT FALSE,
    is_document BOOLEAN NOT NULL DEFAULT FALSE,
    processing_status TEXT NOT NULL DEFAULT 'pending' CHECK (processing_status IN ('pending', 'processing', 'completed', 'failed', 'skipped')),
    analysis_version INT NOT NULL DEFAULT 0,
    analyzed_checksum TEXT NOT NULL DEFAULT '',
    edited_transformation TEXT NOT NULL DEFAULT '',
    captured_at TIMESTAMPTZ,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    purge_after TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    search_tsv TSVECTOR GENERATED ALWAYS AS (
        to_tsvector(
            'english',
            coalesce(original_filename, '') || ' ' ||
            coalesce(title, '') || ' ' ||
            coalesce(short_caption, '') || ' ' ||
            coalesce(detailed_description, '') || ' ' ||
            coalesce(primary_category, '') || ' ' ||
            coalesce(scene_description, '') || ' ' ||
            coalesce(location_name, '') || ' ' ||
            coalesce(extracted_text, '')
        )
    ) STORED
);

CREATE INDEX idx_photos_owner_cursor ON photos (owner_id, uploaded_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_photos_owner_captured ON photos (owner_id, captured_at DESC NULLS LAST, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_photos_owner_trashed ON photos (owner_id, deleted_at DESC, purge_after) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_photos_owner_category ON photos (owner_id, primary_category, uploaded_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_photos_owner_sha256 ON photos (owner_id, sha256_checksum) WHERE deleted_at IS NULL AND sha256_checksum <> '';
CREATE INDEX idx_photos_owner_phash ON photos (owner_id, phash) WHERE deleted_at IS NULL AND phash IS NOT NULL;
CREATE INDEX idx_photos_owner_flags ON photos (owner_id, is_screenshot, is_document, has_people) WHERE deleted_at IS NULL;
CREATE INDEX idx_photos_search_tsv ON photos USING GIN (search_tsv);

-- 5. Photo Embeddings (pgvector)
CREATE TABLE photo_embeddings (
    photo_id UUID PRIMARY KEY REFERENCES photos(id) ON DELETE CASCADE,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    embedding vector(768) NOT NULL,
    model_name TEXT NOT NULL,
    source_checksum TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_photo_embeddings_owner ON photo_embeddings (owner_id);
CREATE INDEX idx_photo_embeddings_hnsw ON photo_embeddings USING hnsw (embedding vector_cosine_ops);

-- 6. Upload Reservations
CREATE TABLE upload_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL,
    cloudinary_public_id TEXT NOT NULL UNIQUE,
    expected_filename TEXT NOT NULL,
    expected_mime_type TEXT NOT NULL,
    reserved_bytes BIGINT NOT NULL CHECK (reserved_bytes > 0),
    sha256_checksum TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved', 'completed', 'expired', 'cancelled')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_upload_reservations_owner_status ON upload_reservations (owner_id, status, expires_at);

-- 7. Albums & Album Photos
CREATE TABLE albums (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    cover_photo_id UUID REFERENCES photos(id) ON DELETE SET NULL,
    is_smart BOOLEAN NOT NULL DEFAULT FALSE,
    smart_status TEXT NOT NULL DEFAULT 'accepted' CHECK (smart_status IN ('suggested', 'accepted', 'rejected')),
    rule_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_albums_owner ON albums (owner_id, updated_at DESC);

CREATE TABLE album_photos (
    album_id UUID NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (album_id, photo_id)
);

CREATE INDEX idx_album_photos_photo ON album_photos (photo_id);

-- 8. Favorites
CREATE TABLE favorites (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, photo_id)
);

CREATE INDEX idx_favorites_user_created ON favorites (user_id, created_at DESC);

-- 9. Tags & Photo Tags
CREATE TABLE tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_tags_name_trgm ON tags USING GIN (name gin_trgm_ops);

CREATE TABLE photo_tags (
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    source TEXT NOT NULL DEFAULT 'ai' CHECK (source IN ('ai', 'user')),
    confidence REAL NOT NULL DEFAULT 1.0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (photo_id, tag_id)
);

CREATE INDEX idx_photo_tags_tag ON photo_tags (tag_id);

-- 10. Categories & Photo Categories
CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO categories (slug, name, description) VALUES
    ('travel', 'Travel', 'Trips, landmarks, beaches, mountains, and vacations'),
    ('nature', 'Nature', 'Landscapes, skies, plants, forests, and oceans'),
    ('food', 'Food', 'Meals, drinks, cooking, and restaurants'),
    ('animals', 'Animals', 'Pets, wildlife, birds, and sea creatures'),
    ('documents', 'Documents', 'Invoices, receipts, forms, notes, and IDs'),
    ('screenshots', 'Screenshots', 'Device screen captures, UI, chats, and code'),
    ('vehicles', 'Vehicles', 'Cars, motorcycles, planes, trains, and boats'),
    ('architecture', 'Architecture', 'Buildings, interiors, bridges, and cityscapes'),
    ('sports', 'Sports', 'Athletics, fitness, games, and outdoor activities'),
    ('events', 'Events', 'Parties, weddings, concerts, and celebrations'),
    ('people', 'People', 'Portraits, group photos, and candid moments'),
    ('other', 'Other', 'Uncategorized or general photographs')
ON CONFLICT (slug) DO NOTHING;

CREATE TABLE photo_categories (
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    confidence REAL NOT NULL DEFAULT 1.0,
    PRIMARY KEY (photo_id, category_id)
);

CREATE INDEX idx_photo_categories_cat ON photo_categories (category_id);

-- 11. Shared Links & Shared Link Photos
CREATE TABLE shared_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    album_id UUID REFERENCES albums(id) ON DELETE SET NULL,
    token_hash TEXT NOT NULL UNIQUE,
    share_type TEXT NOT NULL DEFAULT 'public' CHECK (share_type IN ('public', 'private')),
    title TEXT NOT NULL DEFAULT '',
    recipient_email TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL DEFAULT '',
    allow_download BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    access_count BIGINT NOT NULL DEFAULT 0,
    last_accessed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_shared_links_owner ON shared_links (owner_id, created_at DESC);

CREATE TABLE shared_link_photos (
    shared_link_id UUID NOT NULL REFERENCES shared_links(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    PRIMARY KEY (shared_link_id, photo_id)
);

-- 12. Processing Jobs (Persistent Queue)
CREATE TABLE processing_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    photo_id UUID REFERENCES photos(id) ON DELETE CASCADE,
    job_type TEXT NOT NULL CHECK (job_type IN (
        'analyze_photo',
        'generate_embedding',
        'detect_duplicates',
        'reconcile_metadata',
        'reconcile_storage',
        'cleanup_expired_uploads',
        'purge_expired_trash'
    )),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'cancelled')),
    priority INT NOT NULL DEFAULT 10,
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 5,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key TEXT NOT NULL UNIQUE,
    locked_by TEXT NOT NULL DEFAULT '',
    locked_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_processing_jobs_claim ON processing_jobs (status, next_run_at, priority DESC, created_at)
    WHERE status IN ('pending', 'failed');
CREATE INDEX idx_processing_jobs_stale ON processing_jobs (locked_at)
    WHERE status = 'processing';

-- 13. People & Faces (Biometric Consent Gated)
CREATE TABLE people (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT 'Unnamed Person',
    cover_photo_id UUID REFERENCES photos(id) ON DELETE SET NULL,
    is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_people_owner ON people (owner_id, created_at DESC);

CREATE TABLE faces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    person_id UUID REFERENCES people(id) ON DELETE SET NULL,
    box_x REAL NOT NULL DEFAULT 0,
    box_y REAL NOT NULL DEFAULT 0,
    box_w REAL NOT NULL DEFAULT 0,
    box_h REAL NOT NULL DEFAULT 0,
    confidence REAL NOT NULL DEFAULT 0,
    embedding vector(512),
    provider TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_faces_owner_person ON faces (owner_id, person_id);
CREATE INDEX idx_faces_photo ON faces (photo_id);

-- 14. Notifications & Audit Logs
CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user_created ON notifications (user_id, created_at DESC);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL DEFAULT '',
    resource_id TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_user_created ON audit_logs (user_id, created_at DESC);

-- 15. Pending AI Assistant Action Confirmations
CREATE TABLE ai_action_confirmations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    action_type TEXT NOT NULL,
    summary TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'cancelled', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_confirmations_owner ON ai_action_confirmations (owner_id, status, expires_at);
