package application

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ConversionInfo is returned by PrepareConversion.
type ConversionInfo struct {
	Path     string `json:"path"`
	Platform string `json:"platform"`
}

// PrepareConversion opens a file-picker dialog and returns the selected save's
// path and detected platform ("PC" or "PS4"). The file is not loaded into
// memory; platform detection reads only the container magic.
func (a *App) PrepareConversion() (*ConversionInfo, error) {
	a.journalLog(levelInfo, "save_conversion_source_requested", "save conversion source requested")
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Save File to Convert",
		Filters: []runtime.FileFilter{
			{DisplayName: "Elden Ring Save (*.sl2;*.dat)", Pattern: "*.sl2;*.dat"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		a.journalLog(levelError, "save_conversion_source_failed", "save conversion source selection failed", field("stage", "dialog"))
		return nil, err
	}
	if path == "" {
		a.journalLog(levelInfo, "save_conversion_source_cancelled", "save conversion source selection cancelled")
		return nil, fmt.Errorf("no file selected")
	}

	platform, err := peekSavePlatform(path)
	if err != nil {
		a.journalLog(levelError, "save_conversion_source_failed", "save conversion source selection failed", field("stage", "detect_platform"))
		return nil, err
	}
	fields := []diagnosticField{field("platform", platform)}
	if name := safeSaveFileName(path); name != "" {
		fields = append(fields, field("save_file", name))
	}
	a.journalLog(levelInfo, "save_conversion_source_selected", "save conversion source selected", fields...)
	return &ConversionInfo{Path: path, Platform: platform}, nil
}

// ExecuteConversion loads sourcePath into a local variable (never touching
// a.save), converts it to targetPlatform, opens a save-file dialog and writes
// the result. An existing destination is backed up first. steamIDStr is applied
// only when targetPlatform == "PC"; pass "" for PC→PS4 conversions.
func (a *App) ExecuteConversion(sourcePath string, targetPlatform string, steamIDStr string) (string, error) {
	fields := []diagnosticField{field("target_platform", targetPlatform)}
	if name := safeSaveFileName(sourcePath); name != "" {
		fields = append(fields, field("source_file", name))
	}
	a.journalLog(levelInfo, "save_conversion_requested", "save conversion requested", fields...)
	save, err := core.LoadSave(sourcePath)
	if err != nil {
		a.journalLog(levelError, "save_conversion_failed", "save conversion failed", field("stage", "parse"))
		return "", fmt.Errorf("failed to load source save: %w", err)
	}

	var steamID uint64
	defaultName := "memory.dat"
	if targetPlatform == string(core.PlatformPC) {
		defaultName = "ER0000.sl2"
		steamID, err = strconv.ParseUint(steamIDStr, 10, 64)
		if err != nil {
			a.journalLog(levelError, "save_conversion_failed", "save conversion failed", field("stage", "steam_id"))
			return "", fmt.Errorf("invalid Steam ID: %w", err)
		}
	}
	if err := save.ConvertTo(core.Platform(targetPlatform), steamID); err != nil {
		a.journalLog(levelError, "save_conversion_failed", "save conversion failed", field("stage", "convert"))
		return "", err
	}

	destPath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save Converted File",
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Elden Ring Save (*.sl2;*.dat)", Pattern: "*.sl2;*.dat"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		a.journalLog(levelError, "save_conversion_failed", "save conversion failed", field("stage", "dialog"))
		return "", err
	}
	if destPath == "" {
		a.journalLog(levelInfo, "save_conversion_cancelled", "save conversion cancelled")
		return "", fmt.Errorf("no destination selected")
	}

	if err := writeConvertedSave(save, destPath); err != nil {
		a.journalLog(levelError, "save_conversion_failed", "save conversion failed", field("stage", "write"))
		return "", err
	}
	completed := []diagnosticField{field("target_platform", targetPlatform)}
	if name := safeSaveFileName(destPath); name != "" {
		completed = append(completed, field("save_file", name))
	}
	a.journalLog(levelInfo, "save_conversion_finished", "save conversion finished", completed...)
	return destPath, nil
}

// writeConvertedSave writes save to path and keeps a backup of the file it replaces.
func writeConvertedSave(save *core.SaveFile, path string) error {
	if _, err := os.Stat(path); err == nil {
		if _, err := core.CreateBackup(path); err != nil {
			return fmt.Errorf("backup failed, conversion aborted: %w", err)
		}
		if err := core.PruneBackups(path, 10); err != nil {
			fmt.Printf("Warning: failed to prune old backups: %v\n", err)
		}
	}
	if err := save.SaveFile(path); err != nil {
		return fmt.Errorf("failed to write converted save: %w", err)
	}
	return nil
}

// peekSavePlatform reads the container magic of path to detect the save format.
func peekSavePlatform(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open file: %w", err)
	}
	defer f.Close()

	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil {
		return "", fmt.Errorf("cannot read magic bytes: %w", err)
	}
	platform := core.ClassifyContainer(magic)
	if platform == "" {
		return "", core.ErrUnsupportedContainer
	}
	return string(platform), nil
}
