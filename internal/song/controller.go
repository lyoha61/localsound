package song

import (
	"context"
	"encoding/json"
	"fmt"
	"localsound-backend/internal/httputil"
	"localsound-backend/internal/response"
	"localsound-backend/internal/songfile"
	"localsound-backend/internal/ytdlp"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type SongService interface {
	GetSongs(ctx context.Context) ([]SongDto, error)
	SearchSongs(ctx context.Context, query string) ([]ytdlp.SearchResultItem, error)
	QueueBatchImport(ctx context.Context, tasks []ImportTask) error
	GetFileBySongID(ctx context.Context, idStr string) (string, error)
}

type Controller struct {
	service SongService
	logger  *zap.SugaredLogger
}

type SongDto struct {
	ID        uuid.UUID `db:"id" json:"id"`
	SpotifyID *string   `db:"spotify_id" json:"spotify_id"`
	Title     string    `db:"title" json:"title"`
	Artist    *string   `db:"artist" json:"artist"`
	Album     *string   `db:"album" json:"album"`
	Duration  int       `db:"duration" json:"duration"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
}

type ImportTrackRequest struct {
	Artist string `json:"artist"`
	Title  string `json:"title"`
}

type ImportBatchRequest struct {
	Format songfile.SongFormat  `json:"format"`
	Tracks []ImportTrackRequest `json:"tracks"`
}

type ImportTrackSpotifyRequest struct {
	SpotifyID string `json:"spotify_id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Album     string `json:"album"`
	Duration  int    `json:"duration_ms"`
}

type ImportSpotifyBatchRequest struct {
	DeviceID     string                      `json:"device_id"`
	PlaylistName string                      `json:"playlist_name"`
	Format       songfile.SongFormat         `json:"format"`
	Tracks       []ImportTrackSpotifyRequest `json:"tracks"`
}

func (r *ImportSpotifyBatchRequest) ToTasks() []ImportTask {
	tasks := make([]ImportTask, 0, len(r.Tracks))
	for _, track := range r.Tracks {
		tasks = append(tasks, ImportTask{
			SpotifyID: track.SpotifyID,
			Artist:    track.Artist,
			Title:     track.Title,
			Album:     track.Album,
			Duration:  track.Duration / 1000, // ms -> seconds
			Format:    r.Format,
		})
	}
	return tasks
}

func NewController(service SongService, logger *zap.SugaredLogger) *Controller {
	return &Controller{
		service: service,
		logger:  logger,
	}
}

func (c *Controller) GetSongs(w http.ResponseWriter, r *http.Request) {
	songs, err := c.service.GetSongs(r.Context())
	if err != nil {
		response.JSONError(w, http.StatusInternalServerError, "failed to get songs")
		return
	}

	_ = response.JSON(w, http.StatusOK, songs)
}

func (c *Controller) ImportSongs(w http.ResponseWriter, r *http.Request) {
	var req ImportBatchRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if len(req.Tracks) == 0 {
		http.Error(w, "Tracks list cannot be empty", http.StatusBadRequest)
		return
	}

	if !req.Format.IsValid() {
		http.Error(w, "Invalid audio format", http.StatusBadRequest)
		return
	}

	for i, track := range req.Tracks {
		if strings.TrimSpace(track.Artist) == "" ||
			strings.TrimSpace(track.Title) == "" {
			http.Error(w, fmt.Sprintf("Track at index %d must have non-empty artist and title", i), http.StatusBadRequest)
			return
		}
	}

	w.WriteHeader(http.StatusAccepted)
}

func (c *Controller) GetSongFile(w http.ResponseWriter, r *http.Request) {
	songID := chi.URLParam(r, "id")

	sfPath, err := c.service.GetFileBySongID(r.Context(), songID)
	if err != nil {
		c.logger.Error("Failed to get song file id (%s): %v", songID, err)
		response.JSONError(w, http.StatusInternalServerError, "failed to get song file")
		return
	}

	fileName := filepath.Base(sfPath)
	encodedFileName := url.PathEscape(fileName)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fileName, encodedFileName))

	http.ServeFile(w, r, sfPath)
}

func (c *Controller) SearchSong(w http.ResponseWriter, r *http.Request) {
	query, ok := httputil.GetRequiredQuery(w, r, "q")
	if !ok {
		return
	}

	results, err := c.service.SearchSongs(r.Context(), query)
	if err != nil {
		c.logger.Errorf("Failed to search songs: %v", err)
		response.JSONError(w, http.StatusInternalServerError, "failed to search songs")
		return
	}

	_ = response.JSON(w, http.StatusOK, results)
}

func (c *Controller) ImportSpotify(w http.ResponseWriter, r *http.Request) {
	var req ImportSpotifyBatchRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	// if prettyJSON, err := json.MarshalIndent(req, "", " "); err == nil {
	// 	c.logger.Infof("Received Spotify Import:\n%s", string(prettyJSON))
	// }

	if !req.Format.IsValid() {
		http.Error(w, "Invalid audio format", http.StatusBadRequest)
		return
	}

	c.logger.Infof("Received Spotify import request: %d tracks (playlist: %q, device: %s, format: %s)",
		len(req.Tracks), req.PlaylistName, req.DeviceID, req.Format)

	for i, track := range req.Tracks {
		if strings.TrimSpace(track.Artist) == "" ||
			strings.TrimSpace(track.Title) == "" {
			http.Error(w, fmt.Sprintf("Track at index %d must have non-empty artist and title", i), http.StatusBadRequest)
			return
		}
	}

	tasks := req.ToTasks()
	if err := c.service.QueueBatchImport(r.Context(), tasks); err != nil {
		c.logger.Errorf("Failed to queue Spotify import: %v", err)
		response.JSONError(w, http.StatusInternalServerError, "failed to queue import tasks")
		return
	}

	w.WriteHeader(http.StatusAccepted)
}
