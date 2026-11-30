package song

import (
	"time"

	"github.com/google/uuid"
)

type SongEntity struct {
	ID        uuid.UUID `db:"id" json:"id"`
	SpotifyID *string   `db:"spotify_id" json:"spotify_id,omitempty"`
	Title     string    `db:"title" json:"title"`
	Artist    *string   `db:"artist" json:"artist"`
	Album     *string   `db:"album" json:"album"`
	Duration  int       `db:"duration" json:"duration"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

func (s *SongEntity) ToDto() SongDto {
	return SongDto{
		ID:        s.ID,
		SpotifyID: s.SpotifyID,
		Title:     s.Title,
		Artist:    s.Artist,
		Album:     s.Album,
		Duration:  s.Duration,
		CreatedAt: s.CreatedAt,
	}
}

type SongMetadata struct {
	Title    string
	Artist   string
	Album    string
	Duration int
	Format   string
	FileSize int64
}
