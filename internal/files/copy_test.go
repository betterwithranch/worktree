package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopier_CopySingleFile(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source file
	srcFile := filepath.Join(srcDir, "test.txt")
	if err := os.WriteFile(srcFile, []byte("hello world"), 0644); err != nil {
		t.Fatalf("failed to create source file: %v", err)
	}

	// Copy file
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"test.txt"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Error != nil {
		t.Fatalf("copy had error: %v", results[0].Error)
	}
	if results[0].Skipped {
		t.Fatalf("copy was unexpectedly skipped: %s", results[0].SkipReason)
	}

	// Verify destination file exists
	dstFile := filepath.Join(dstDir, "test.txt")
	content, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatalf("failed to read destination file: %v", err)
	}
	if string(content) != "hello world" {
		t.Errorf("expected content 'hello world', got '%s'", string(content))
	}
}

func TestCopier_CopyDirectory(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source directory with files
	subDir := filepath.Join(srcDir, "config")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create source directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "file1.txt"), []byte("file1"), 0644); err != nil {
		t.Fatalf("failed to create file1: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "file2.txt"), []byte("file2"), 0644); err != nil {
		t.Fatalf("failed to create file2: %v", err)
	}

	// Copy directory
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"config/"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Error != nil {
		t.Fatalf("copy had error: %v", results[0].Error)
	}

	// Verify destination files exist
	if _, err := os.Stat(filepath.Join(dstDir, "config", "file1.txt")); err != nil {
		t.Errorf("file1.txt not found: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "config", "file2.txt")); err != nil {
		t.Errorf("file2.txt not found: %v", err)
	}
}

func TestCopier_SkipExisting(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source file
	srcFile := filepath.Join(srcDir, "test.txt")
	if err := os.WriteFile(srcFile, []byte("source content"), 0644); err != nil {
		t.Fatalf("failed to create source file: %v", err)
	}

	// Create destination file (already exists)
	dstFile := filepath.Join(dstDir, "test.txt")
	if err := os.WriteFile(dstFile, []byte("existing content"), 0644); err != nil {
		t.Fatalf("failed to create destination file: %v", err)
	}

	// Copy file (should skip)
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"test.txt"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Skipped {
		t.Fatalf("expected copy to be skipped")
	}
	if results[0].SkipReason != "destination already exists" {
		t.Errorf("unexpected skip reason: %s", results[0].SkipReason)
	}

	// Verify destination file wasn't overwritten
	content, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatalf("failed to read destination file: %v", err)
	}
	if string(content) != "existing content" {
		t.Errorf("destination file was unexpectedly overwritten")
	}
}

func TestCopier_Overwrite(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source file
	srcFile := filepath.Join(srcDir, "test.txt")
	if err := os.WriteFile(srcFile, []byte("new content"), 0644); err != nil {
		t.Fatalf("failed to create source file: %v", err)
	}

	// Create destination file (already exists)
	dstFile := filepath.Join(dstDir, "test.txt")
	if err := os.WriteFile(dstFile, []byte("old content"), 0644); err != nil {
		t.Fatalf("failed to create destination file: %v", err)
	}

	// Copy file with overwrite
	copier := NewCopier(srcDir, dstDir, true)
	results, err := copier.Copy([]string{"test.txt"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Skipped {
		t.Fatalf("copy was unexpectedly skipped")
	}

	// Verify destination file was overwritten
	content, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatalf("failed to read destination file: %v", err)
	}
	if string(content) != "new content" {
		t.Errorf("expected 'new content', got '%s'", string(content))
	}
}

func TestCopier_GlobPattern(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source files
	configDir := filepath.Join(srcDir, "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "app.yml"), []byte("app config"), 0644); err != nil {
		t.Fatalf("failed to create app.yml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "db.yml"), []byte("db config"), 0644); err != nil {
		t.Fatalf("failed to create db.yml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "readme.txt"), []byte("readme"), 0644); err != nil {
		t.Fatalf("failed to create readme.txt: %v", err)
	}

	// Copy only .yml files using glob
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"config/*.yml"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	// Check results - should have 2 files
	copiedCount := 0
	for _, r := range results {
		if !r.Skipped && r.Error == nil {
			copiedCount++
		}
	}
	if copiedCount != 2 {
		t.Fatalf("expected 2 copied files, got %d", copiedCount)
	}

	// Verify .yml files exist
	if _, err := os.Stat(filepath.Join(dstDir, "config", "app.yml")); err != nil {
		t.Errorf("app.yml not found: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "config", "db.yml")); err != nil {
		t.Errorf("db.yml not found: %v", err)
	}

	// Verify .txt file does NOT exist
	if _, err := os.Stat(filepath.Join(dstDir, "config", "readme.txt")); err == nil {
		t.Errorf("readme.txt should not have been copied")
	}
}

func TestCopier_SkipMissingSource(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Copy non-existent file (should skip, not error)
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"nonexistent.txt"})
	if err != nil {
		t.Fatalf("Copy should not fail for missing source: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Skipped {
		t.Fatalf("expected copy to be skipped for missing source")
	}
	if results[0].SkipReason != "source does not exist" {
		t.Errorf("unexpected skip reason: %s", results[0].SkipReason)
	}
}

func TestCopier_DryRun(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source file
	srcFile := filepath.Join(srcDir, "test.txt")
	if err := os.WriteFile(srcFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to create source file: %v", err)
	}

	// Dry run
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.DryRun([]string{"test.txt"})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}

	// Check results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Skipped {
		t.Fatalf("unexpected skip in dry run")
	}

	// Verify file was NOT actually copied
	dstFile := filepath.Join(dstDir, "test.txt")
	if _, err := os.Stat(dstFile); err == nil {
		t.Errorf("file should not exist after dry run")
	}
}

func TestCopier_PreservesPermissions(t *testing.T) {
	// Create temp directories
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create source file with specific permissions
	srcFile := filepath.Join(srcDir, "script.sh")
	if err := os.WriteFile(srcFile, []byte("#!/bin/bash\necho hello"), 0755); err != nil {
		t.Fatalf("failed to create source file: %v", err)
	}

	// Copy file
	copier := NewCopier(srcDir, dstDir, false)
	results, err := copier.Copy([]string{"script.sh"})
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	if results[0].Error != nil {
		t.Fatalf("copy had error: %v", results[0].Error)
	}

	// Verify permissions were preserved
	dstFile := filepath.Join(dstDir, "script.sh")
	info, err := os.Stat(dstFile)
	if err != nil {
		t.Fatalf("failed to stat destination file: %v", err)
	}

	// Check executable bit is set
	if info.Mode()&0100 == 0 {
		t.Errorf("expected executable permission, got %v", info.Mode())
	}
}

func TestExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test.txt")

	// File doesn't exist
	if Exists(file) {
		t.Errorf("Exists returned true for non-existent file")
	}

	// Create file
	if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}

	// File exists
	if !Exists(file) {
		t.Errorf("Exists returned false for existing file")
	}
}

func TestIsDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test.txt")

	// Create file
	if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}

	// Directory
	if !IsDir(dir) {
		t.Errorf("IsDir returned false for directory")
	}

	// File
	if IsDir(file) {
		t.Errorf("IsDir returned true for file")
	}

	// Non-existent
	if IsDir(filepath.Join(dir, "nonexistent")) {
		t.Errorf("IsDir returned true for non-existent path")
	}
}

func TestEnsureDir(t *testing.T) {
	dir := t.TempDir()
	newDir := filepath.Join(dir, "a", "b", "c")

	// Create nested directory
	if err := EnsureDir(newDir); err != nil {
		t.Fatalf("EnsureDir failed: %v", err)
	}

	// Verify directory exists
	if !IsDir(newDir) {
		t.Errorf("directory was not created")
	}

	// Calling again should not error
	if err := EnsureDir(newDir); err != nil {
		t.Errorf("EnsureDir failed on existing directory: %v", err)
	}
}
