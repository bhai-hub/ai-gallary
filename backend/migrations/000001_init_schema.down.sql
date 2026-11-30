-- Rollback AI Gallery initial schema

DROP TABLE IF EXISTS ai_action_confirmations;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS faces;
DROP TABLE IF EXISTS people;
DROP TABLE IF EXISTS processing_jobs;
DROP TABLE IF EXISTS shared_link_photos;
DROP TABLE IF EXISTS shared_links;
DROP TABLE IF EXISTS photo_categories;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS photo_tags;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS favorites;
DROP TABLE IF EXISTS album_photos;
DROP TABLE IF EXISTS albums;
DROP TABLE IF EXISTS upload_reservations;
DROP TABLE IF EXISTS photo_embeddings;
DROP TABLE IF EXISTS photos;
DROP TABLE IF EXISTS storage_usage;
DROP TABLE IF EXISTS user_settings;
DROP TABLE IF EXISTS users;
