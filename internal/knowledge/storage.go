package knowledge

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/storage"
)

// FileStore abstracts saving, reading, and deleting uploaded Knowledge Base
// source files across local disk and S3.
type FileStore struct {
	storageType string
	localBase   string
	s3          *storage.S3Client
}

// NewFileStore creates a FileStore configured from StorageConfig and optional S3Client.
func NewFileStore(cfg *config.StorageConfig, s3Client *storage.S3Client) *FileStore {
	storageType := "local"
	localPath := "./uploads"
	if cfg != nil {
		if cfg.Type != "" {
			storageType = strings.ToLower(cfg.Type)
		}
		if cfg.LocalPath != "" {
			localPath = cfg.LocalPath
		}
	}
	return &FileStore{
		storageType: storageType,
		localBase:   localPath,
		s3:          s3Client,
	}
}

// BuildStorageKey constructs a tenant-scoped relative key for a source file.
func BuildStorageKey(orgID, sourceID uuid.UUID, safeFilename string) string {
	return filepath.ToSlash(filepath.Join("knowledge", orgID.String(), sourceID.String(), safeFilename))
}

// Save stores bytes at key and returns the normalized storage key.
func (f *FileStore) Save(ctx context.Context, key, contentType string, data []byte) error {
	if f.storageType == "s3" && f.s3 != nil {
		return f.s3.Upload(ctx, key, bytes.NewReader(data), contentType)
	}

	fullPath, err := f.safeLocalPath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return fmt.Errorf("create knowledge storage dir: %w", err)
	}
	if err := os.WriteFile(fullPath, data, 0o600); err != nil {
		return fmt.Errorf("write knowledge file: %w", err)
	}
	return nil
}

// Read loads bytes from key.
func (f *FileStore) Read(ctx context.Context, key string) ([]byte, error) {
	if f.storageType == "s3" && f.s3 != nil {
		return f.s3.Download(ctx, key)
	}

	fullPath, err := f.safeLocalPath(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("read knowledge file: %w", err)
	}
	return data, nil
}

// Delete removes the stored file at key (no-op if key is empty or already absent).
func (f *FileStore) Delete(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	if f.storageType == "s3" && f.s3 != nil {
		return f.s3.Delete(ctx, key)
	}

	fullPath, err := f.safeLocalPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete knowledge file: %w", err)
	}
	return nil
}

func (f *FileStore) safeLocalPath(key string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(key))
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("invalid storage key %q", key)
	}
	baseAbs, err := filepath.Abs(f.localBase)
	if err != nil {
		return "", fmt.Errorf("resolve storage base: %w", err)
	}
	targetAbs, err := filepath.Abs(filepath.Join(baseAbs, cleaned))
	if err != nil {
		return "", fmt.Errorf("resolve storage target: %w", err)
	}
	if !strings.HasPrefix(targetAbs, baseAbs+string(filepath.Separator)) && targetAbs != baseAbs {
		return "", fmt.Errorf("storage key escapes base directory: %q", key)
	}
	return targetAbs, nil
}
