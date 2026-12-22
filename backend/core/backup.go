package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const backupStampLayout = "20060102_150405"

// CreateBackup creates a copy of the file at the given path.
// The backup file is named: original_filename.YYYYMMDD_HHMMSS.bak
// Returns the path to the created backup file.
func CreateBackup(path string) (string, error) {
	sourceFile, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("failed to open source file for backup: %w", err)
	}
	defer sourceFile.Close()

	// Generate backup filename with timestamp
	timestamp := time.Now().Format(backupStampLayout)
	backupPath := fmt.Sprintf("%s.%s.bak", path, timestamp)

	destFile, err := os.Create(backupPath)
	if err != nil {
		return "", fmt.Errorf("failed to create backup file: %w", err)
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return "", fmt.Errorf("failed to copy data to backup: %w", err)
	}

	// Ensure data is synced to disk
	err = destFile.Sync()
	if err != nil {
		return "", fmt.Errorf("failed to sync backup file to disk: %w", err)
	}

	return backupPath, nil
}

// PruneBackups removes the oldest automatic backups of a file, keeping at most max.
// Only <path>.<YYYYMMDD_HHMMSS>.bak files without a .json sidecar count as
// automatic: a sidecar marks a Save Manager backup, which is never removed.
// The newest automatic backup is always kept.
func PruneBackups(path string, max int) error {
	dir := filepath.Dir(path)
	prefix := filepath.Base(path) + "."

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read backup directory: %w", err)
	}

	var backups []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".bak") {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".bak")
		if _, err := time.Parse(backupStampLayout, stamp); err != nil {
			continue
		}
		backupPath := filepath.Join(dir, name)
		if _, err := os.Stat(backupPath + ".json"); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		backups = append(backups, backupPath)
	}

	if max < 1 {
		max = 1
	}
	if len(backups) <= max {
		return nil
	}

	sort.Strings(backups) // timestamp format → alphabetical = chronological
	for _, p := range backups[:len(backups)-max] {
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("failed to remove old backup %s: %w", p, err)
		}
	}
	return nil
}
