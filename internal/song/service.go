package song

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"localsound-backend/internal/lyrics"
	"localsound-backend/internal/songfile"
	"localsound-backend/internal/ytdlp"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type Service struct {
	songRepo        *Repository
	songFileRepo    *songfile.Repository
	metadataService *MetadataService
	lyricsService   *lyrics.Service
	ytdlpService    *ytdlp.Service
	logger          *zap.SugaredLogger
	importQueue     chan ImportTask
}

type ImportTask struct {
	SpotifyID string
	Format    songfile.SongFormat
	Artist    string
	Title     string
	Album     string
	Duration  int
}

type CreateSongParams struct {
	AudioPath string
	SpotifyID *string
}

type DownloadParams struct {
	URL       string
	Options   ytdlp.DownloadOptions
	SpotifyID *string
}

func NewService(
	songRepo *Repository,
	songFileRepo *songfile.Repository,
	metadataService *MetadataService,
	lyricsService *lyrics.Service,
	ytdlpService *ytdlp.Service,
	logger *zap.SugaredLogger,
) *Service {
	return &Service{
		songRepo:        songRepo,
		songFileRepo:    songFileRepo,
		metadataService: metadataService,
		lyricsService:   lyricsService,
		ytdlpService:    ytdlpService,
		logger:          logger,
		importQueue:     make(chan ImportTask, 1000),
	}
}

func (s *Service) Create(ctx context.Context, params CreateSongParams) (*SongEntity, error) {
	meta, err := s.metadataService.GetData(params.AudioPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract metadata from %s: %w", params.AudioPath, err)
	}

	format := songfile.ParseSongFormat(meta.Format)

	var artistPtr *string
	if meta.Artist != "" {
		artistPtr = &meta.Artist
	}
	var albumPtr *string
	if meta.Album != "" {
		albumPtr = &meta.Album
	}

	songEntity := &SongEntity{
		SpotifyID: params.SpotifyID,
		Title:     meta.Title,
		Artist:    artistPtr,
		Album:     albumPtr,
		Duration:  meta.Duration,
	}

	if err := s.songRepo.Create(ctx, songEntity); err != nil {
		return nil, fmt.Errorf("failed to save song entity: %w", err)
	}

	songFileEntity := &songfile.SongFileEntity{
		SongID:   songEntity.ID,
		FilePath: params.AudioPath,
		Format:   format,
		FileSize: meta.FileSize,
	}

	if err := s.songFileRepo.Create(ctx, songFileEntity); err != nil {
		return nil, fmt.Errorf("failed to save song file entity: %w", err)
	}

	if err := s.lyricsService.Create(ctx, songEntity.ID); err != nil {
		s.logger.Errorf("Failed to queue lyrics creation for song %s: %v", songEntity.ID, err)
	}

	s.logger.Infof("Audio file %s saved in DB with song id=%s", filepath.Base(params.AudioPath), songEntity.ID)
	return songEntity, nil
}

func (s *Service) GetSongs(ctx context.Context) ([]SongDto, error) {
	rawSongs, err := s.songRepo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("Failed to get songs from DB: %w", err)
	}

	songs := make([]SongDto, 0, len(rawSongs))

	for _, rawSong := range rawSongs {
		songs = append(songs, rawSong.ToDto())
	}

	return songs, nil
}

func (s *Service) GetFileBySongID(ctx context.Context, idStr string) (string, error) {
	songUUID, err := uuid.Parse(idStr)
	if err != nil {
		return "", fmt.Errorf("invalid song id %q: %w", idStr, err)
	}

	sf, err := s.songFileRepo.GetBySongID(ctx, songUUID)
	if err != nil {
		return "", fmt.Errorf("failed to find song: %w", err)
	}

	return sf.FilePath, nil
}

func (s *Service) QueueBatchImport(ctx context.Context, tasks []ImportTask) error {
	spotifyIDs := extractSpotifyIDs(tasks)

	existingIDs, err := s.songRepo.FindExistsSpotifyIDs(ctx, spotifyIDs)
	if err != nil {
		s.logger.Warnf("Failed to check existing spotify IDs: %v", err)
	}

	existingMap := make(map[string]bool, len(existingIDs))
	for _, id := range existingIDs {
		existingMap[id] = true
	}

	queuedCount := 0
	for _, task := range tasks {
		if existingMap[task.SpotifyID] {
			continue
		}

		select {
		case s.importQueue <- task:
			queuedCount++
		case <-ctx.Done():
			return ctx.Err()
		default:
			return errors.New("import queue is full")
		}
	}

	s.logger.Infof("Queued %d new tracks for import (skipped %d already existing)",
		queuedCount, len(tasks)-queuedCount)
	return nil
}

func (s *Service) SearchSongs(ctx context.Context, query string) ([]ytdlp.SearchResultItem, error) {
	resulst, err := s.ytdlpService.SearchAll(ctx, query, 5)
	if err != nil {
		return nil, fmt.Errorf("Failed to search songs '%s': '%w'", query, err)
	}

	if resulst == nil {
		return []ytdlp.SearchResultItem{}, nil
	}
	return resulst, nil
}

func extractSpotifyIDs(tasks []ImportTask) []string {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if task.SpotifyID != "" {
			ids = append(ids, task.SpotifyID)
		}
	}

	return ids
}
