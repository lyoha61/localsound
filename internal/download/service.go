package download

import (
	"context"
	"fmt"

	"localsound-backend/internal/song"
	"localsound-backend/internal/storage"
	"localsound-backend/internal/ytdlp"

	"go.uber.org/zap"
)

type Service struct {
	ytdlpService   *ytdlp.Service
	storageService *storage.StorageService
	songService    *song.Service
	logger         *zap.SugaredLogger
}

func NewService(
	ytdlpService *ytdlp.Service,
	storageService *storage.StorageService,
	songService *song.Service,
	logger *zap.SugaredLogger,
) *Service {
	return &Service{
		ytdlpService:   ytdlpService,
		storageService: storageService,
		songService:    songService,
		logger:         logger,
	}
}

func (s *Service) Download(ctx context.Context, params song.DownloadParams) (string, error) {
	outputDir := s.storageService.GetSongsDirectory()

	audioPath, err := s.ytdlpService.Download(ctx, params.URL, params.Options, outputDir)
	if err != nil {
		return "", fmt.Errorf("failed to download via yt-dlp: %w", err)
	}

	songParams := song.CreateSongParams{
		AudioPath: audioPath,
		SpotifyID: params.SpotifyID,
	}

	if _, err := s.songService.Create(ctx, songParams); err != nil {
		s.logger.Errorf("Failed to persist song metadata for %s: %v", audioPath, err)
	}

	s.logger.Infof("URL processed: %s", params.URL)
	return audioPath, nil
}
