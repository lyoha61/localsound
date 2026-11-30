-- +goose Up
ALTER TABLE songs ADD COLUMN spotify_id TEXT;
CREATE UNIQUE INDEX idx_songs_spotify_id ON songs(spotify_id)
WHERE spotify_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_songs_spotify_id;
ALTER TABLE songs DROP COLUMN IF EXISTS spotify_id;
