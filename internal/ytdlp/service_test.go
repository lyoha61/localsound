package ytdlp_test

import (
	"context"
	"localsound-backend/internal/ytdlp"

	"testing"
	"time"

	"go.uber.org/zap"
)

func TestService_Search_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	logger := zap.NewNop().Sugar()
	svc := ytdlp.NewService(false, "", logger)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	query := "Гуф Не все потеряно"
	limitPerSource := 3

	results, err := svc.SearchAll(ctx, query, limitPerSource)
	if err != nil {
		t.Fatalf("SearchAll failed: %v", err)
	}

	if len(results) == 0 {
		t.Fatal("expected at least 1 track, got 0")
	}

	t.Logf("Found %d tracks across platforms:", len(results))
	for i, track := range results {
		t.Logf("[%d] [%s] %s — %s (%.0fs) | URL: %s",
			i+1,
			track.Source,
			track.Uploader,
			track.Title,
			track.Duration,
			track.URL,
		)
	}
}

func TestSearchYouTube_NoisyResults(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	logger := zap.NewNop().Sugar()
	svc := ytdlp.NewService(false, "", logger)
	// TVETH - Дом может возвращать реакции и разборы вместо самого трека
	results, err := svc.SearchPlatform(context.Background(), ytdlp.PlatformYouTube, "TVETH, LIL SMOOKY, Boulevard Depo - Дом", 5)

	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	for i, item := range results {
		t.Logf("[%d] title=%q duration=%.0fs url=%s", i, item.Title, item.Duration, item.URL)
	}
}
