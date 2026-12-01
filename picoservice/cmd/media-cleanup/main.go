package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"picoservice/internal/app"
	"picoservice/internal/dao/mongodb"
)

const jobTimeout = 5 * time.Minute

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("media cleanup job stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := app.MediaCleanupConfigFromEnv()
	if err != nil {
		return err
	}

	db, err := mongodb.OpenFromEnv()
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.Close(ctx); err != nil {
			logger.Error("close mongodb", "error", err)
		}
	}()

	job, err := app.NewMediaCleanupJob(db, cfg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	defer cancel()

	result, err := job.Run(ctx)
	if err != nil {
		logger.Error("media cleanup job failed",
			"error", err,
			"expired", result.Expired,
			"pending", result.Pending,
			"deleting", result.Deleting,
			"deleted", result.Deleted,
			"failed", result.Failed,
		)
		return err
	}

	logger.Info("media cleanup job completed",
		"expired", result.Expired,
		"pending", result.Pending,
		"deleting", result.Deleting,
		"deleted", result.Deleted,
		"failed", result.Failed,
	)
	return nil
}
