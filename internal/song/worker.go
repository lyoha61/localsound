package song

import (
	"context"
	"fmt"
	"localsound-backend/internal/ytdlp"
	"math"
	"strings"

	"go.uber.org/zap"
)

type DownloadService interface {
	Download(ctx context.Context, params DownloadParams) (string, error)
}

type Worker struct {
	service     *Service
	downloadSvc DownloadService
	logger      *zap.SugaredLogger
}

func NewWorker(service *Service, downloadSvc DownloadService, logger *zap.SugaredLogger) *Worker {
	return &Worker{
		service:     service,
		downloadSvc: downloadSvc,
		logger:      logger,
	}
}

func (w *Worker) Start(ctx context.Context) {
	w.logger.Infof("Starting song worker")

	for {
		select {
		case <-ctx.Done():
			w.logger.Infof("Stopping song worker")
			return
		case task, ok := <-w.service.importQueue:
			if !ok {
				w.logger.Infof("Song import queue closed")
				return
			}
			w.processTask(ctx, task)
		}
	}
}

func (w *Worker) processTask(ctx context.Context, task ImportTask) {
	w.logger.Infof("Processings import task: %s - %s", task.Artist, task.Title)

	query := strings.TrimSpace(fmt.Sprintf("%s - %s", task.Artist, task.Title))

	results, err := w.service.ytdlpService.SearchPlatform(ctx, ytdlp.PlatformSoundCloud, query, 1)
	if err != nil || len(results) == 0 {
		w.logger.Infof("SoundCloud search empty, failed or have DRM protect, trying YouTube for: %s", query)
		ytResults, ytErr := w.service.ytdlpService.SearchPlatform(ctx, ytdlp.PlatformYouTube, query, 5)
		if ytErr != nil || len(ytResults) == 0 {
			w.logger.Errorf("Track not found on any platform: %s", query)
			return
		}

		results = []ytdlp.SearchResultItem{matchByDuration(ytResults, task.Duration)}
	}

	bestMatch := results[0]
	w.logger.Infof("Found track [%s]: %s (%s)", bestMatch.Source, bestMatch.Title, bestMatch.URL)

	options := ytdlp.DownloadOptions{
		ExtractAudio: true,
		AudioFormat:  string(task.Format),
	}

	var spotifyID *string
	if task.SpotifyID != "" {
		spotifyID = &task.SpotifyID
	}

	params := DownloadParams{
		URL:       bestMatch.URL,
		Options:   options,
		SpotifyID: spotifyID,
	}

	filePath, err := w.downloadSvc.Download(ctx, params)
	if err != nil && bestMatch.Source == ytdlp.PlatformSoundCloud {
		w.logger.Warnf("SoundCloud failed (%v), retrying YouTube for: %s", err, query)
		ytResults, ytErr := w.service.ytdlpService.SearchPlatform(ctx, ytdlp.PlatformYouTube, query, 5)

		if ytErr == nil && len(ytResults) > 0 {
			params.URL = matchByDuration(ytResults, task.Duration).URL
			filePath, err = w.downloadSvc.Download(ctx, params)
		} else {
			w.logger.Warnf("YouTube fallback found no results for %q (err: %v)", query, ytErr)
		}
	}

	if err != nil {
		w.logger.Errorf("Failed to download track %s: %v", query, err)
		return
	}

	w.logger.Infof("Successfully imported track to: %s", filePath)
}

func matchByDuration(results []ytdlp.SearchResultItem, expectedDuration int) ytdlp.SearchResultItem {
	if expectedDuration > 0 {
		for _, item := range results {
			if math.Abs(item.Duration-float64(expectedDuration)) <= 15 {
				return item
			}
		}
	}
	return results[0]
}
