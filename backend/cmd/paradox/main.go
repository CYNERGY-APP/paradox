// Command paradox runs the Paradox API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/CYNERGY-APP/paradox/backend/internal/config"
	"github.com/CYNERGY-APP/paradox/backend/internal/conflict"
	"github.com/CYNERGY-APP/paradox/backend/internal/extract"
	"github.com/CYNERGY-APP/paradox/backend/internal/gitrepo"
	"github.com/CYNERGY-APP/paradox/backend/internal/httpapi"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
	"github.com/CYNERGY-APP/paradox/backend/internal/llm"
	"github.com/CYNERGY-APP/paradox/backend/internal/secret"
	"github.com/CYNERGY-APP/paradox/backend/internal/service"
	"github.com/CYNERGY-APP/paradox/backend/internal/store"
)

const (
	readHeaderTimeout = 10 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 15 * time.Second
	interruptedReason = "interrupted by server restart"
)

func main() {
	if err := run(); err != nil {
		slog.Error("paradox stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger, err := newLogger(cfg.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()
	if failed, err := db.FailUnfinishedAnalyses(ctx, interruptedReason); err != nil {
		return err
	} else if failed > 0 {
		logger.Warn("marked unfinished analyses as failed", "count", failed)
	}

	extractor, detector, err := newAnalyzers(cfg.LLM)
	if err != nil {
		return err
	}
	analyses := service.NewAnalysisService(ctx, db, extractor, detector, cfg.ConflictWorkers,
		ingest.Limits{MaxFileBytes: cfg.MaxFileBytes, MaxFiles: cfg.MaxFiles}, logger)
	secrets, err := secret.LoadOrCreateBox(cfg.SecretKeyFile)
	if err != nil {
		return err
	}
	projects := service.NewProjectService(db, cfg.AllowedRoots, service.RepositoryConfig{
		Git: gitrepo.New(cfg.GitTimeout), Secrets: secrets, Dir: cfg.ReposDir,
	}, logger)
	folders := service.NewFolderService(cfg.AllowedRoots)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.NewRouter(projects, analyses, folders, logger),
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("paradox listening", "addr", cfg.Addr, "extractor", extractor.Name(), "conflict_detector", detector.Name(),
			"db", cfg.DBPath)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	case <-ctx.Done():
		logger.Info("shutting down")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	analyses.Wait()
	if shutdownErr != nil {
		return fmt.Errorf("shutdown: %w", shutdownErr)
	}
	return nil
}

// newAnalyzers pairs the extractor with its conflict detector: the heuristic mode uses the
// rule-based detector, and every LLM provider uses the LLM judge.
func newAnalyzers(cfg config.LLM) (extract.Extractor, conflict.Detector, error) {
	if cfg.Provider == config.ProviderHeuristic {
		return extract.NewHeuristicExtractor(), conflict.NewRuleDetector(), nil
	}
	provider, err := llm.New(cfg)
	if err != nil {
		return nil, nil, err
	}
	return extract.NewLLMExtractor(provider), conflict.NewLLMJudge(provider), nil
}

func newLogger(level string) (*slog.Logger, error) {
	var slogLevel slog.Level
	if err := slogLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("PARADOX_LOG_LEVEL: %w", err)
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slogLevel})), nil
}
