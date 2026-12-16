package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func forteriaTestControl(ctx context.Context, method, relativePath string) error {
	controlDir := os.Getenv("FORTERIA_TEST_GITALY_CONTROL_DIR")
	if controlDir == "" {
		return nil
	}
	blockPath := filepath.Join(controlDir, "block")
	blockedPath, err := os.ReadFile(blockPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(blockedPath)) != relativePath {
		return nil
	}
	if err := os.WriteFile(filepath.Join(controlDir, "started"), []byte(method+" "+relativePath), 0o600); err != nil {
		return err
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(blockPath); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
