package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/config"
)

// NewWithLocalFallback returns R2 storage when configured, otherwise files on
// local disk under localDir when set, otherwise the disabled no-op storage.
func NewWithLocalFallback(cfg config.R2Config, localDir string) Storage {
	if s := NewStorage(cfg); s.Enabled() {
		return s
	}
	if strings.TrimSpace(localDir) == "" {
		return &noopStorage{}
	}
	return NewLocal(localDir)
}

// NewStreamStorage returns a StreamStorage configured with an optional bucket
// override (reusing the R2 credentials when enabled), falling back to localDir.
func NewStreamStorage(cfg config.R2Config, overrideBucket string, localDir string) StreamStorage {
	if b := strings.TrimSpace(overrideBucket); b != "" {
		cfg.BucketName = b
	}
	if s, ok := NewStorage(cfg).(StreamStorage); ok && s.Enabled() {
		return s
	}
	if strings.TrimSpace(localDir) == "" {
		return &noopStorage{}
	}
	return NewLocalStream(localDir)
}

type localStorage struct{ root string }

// NewLocal stores objects as files under root.
func NewLocal(root string) Storage { return &localStorage{root: root} }

// NewLocalStream stores objects as files under root with streaming support.
func NewLocalStream(root string) StreamStorage { return &localStorage{root: root} }

func (s *localStorage) Enabled() bool { return true }

func (s *localStorage) ProviderName() string { return "local" }

func (s *localStorage) BucketName() string { return s.root }

// path maps a key to a file inside root and refuses anything that would
// escape it (absolute paths, "..").
func (s *localStorage) path(key string) (string, error) {
	if key == "" || strings.HasPrefix(key, "/") || strings.HasPrefix(key, "\\") {
		return "", fmt.Errorf("invalid storage key")
	}
	clean := filepath.Clean(filepath.FromSlash(key))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid storage key")
	}
	return filepath.Join(s.root, clean), nil
}

func (s *localStorage) Upload(_ context.Context, key string, content []byte, _ string) (string, error) {
	p, err := s.path(key)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return "", fmt.Errorf("failed to prepare storage: %w", err)
	}
	if err := os.WriteFile(p, content, 0o640); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	return key, nil
}

func (s *localStorage) Download(_ context.Context, key string) ([]byte, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func (s *localStorage) Delete(_ context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *localStorage) UploadStream(_ context.Context, key string, r io.ReadSeeker, _ int64, _ string) (string, error) {
	p, err := s.path(key)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return "", fmt.Errorf("failed to prepare storage: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return "", fmt.Errorf("failed to open target file: %w", err)
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("failed to stream write file: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("failed to close file: %w", err)
	}
	return key, nil
}

func (s *localStorage) DownloadStream(_ context.Context, key string) (io.ReadCloser, int64, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}
