package files

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CopyResult represents the result of a copy operation
type CopyResult struct {
	Source      string
	Destination string
	IsDir       bool
	Skipped     bool
	SkipReason  string
	Error       error
}

// Copier handles file and directory copy operations
type Copier struct {
	sourceRoot string
	destRoot   string
	overwrite  bool
}

// NewCopier creates a new file copier
func NewCopier(sourceRoot, destRoot string, overwrite bool) *Copier {
	return &Copier{
		sourceRoot: sourceRoot,
		destRoot:   destRoot,
		overwrite:  overwrite,
	}
}

// Copy copies files/directories based on the provided patterns
// Supports glob patterns like "config/*.key" or "certs/"
func (c *Copier) Copy(patterns []string) ([]CopyResult, error) {
	var results []CopyResult

	for _, pattern := range patterns {
		patternResults, err := c.copyPattern(pattern)
		if err != nil {
			return results, fmt.Errorf("failed to copy pattern %q: %w", pattern, err)
		}
		results = append(results, patternResults...)
	}

	return results, nil
}

// copyPattern handles a single copy pattern
func (c *Copier) copyPattern(pattern string) ([]CopyResult, error) {
	var results []CopyResult

	sourcePath := filepath.Join(c.sourceRoot, pattern)
	destPath := filepath.Join(c.destRoot, pattern)

	// Check if pattern ends with / (directory indicator)
	isExplicitDir := strings.HasSuffix(pattern, "/") || strings.HasSuffix(pattern, string(filepath.Separator))

	// Check if pattern contains glob characters
	if strings.ContainsAny(pattern, "*?[") {
		// Handle glob pattern
		matches, err := filepath.Glob(sourcePath)
		if err != nil {
			return nil, fmt.Errorf("invalid glob pattern: %w", err)
		}

		for _, match := range matches {
			// Calculate relative path from source root
			relPath, err := filepath.Rel(c.sourceRoot, match)
			if err != nil {
				return nil, fmt.Errorf("failed to get relative path: %w", err)
			}

			result := c.copyPath(match, filepath.Join(c.destRoot, relPath))
			results = append(results, result)
		}
		return results, nil
	}

	// Check source path type
	info, err := os.Stat(sourcePath)
	if os.IsNotExist(err) {
		// Source doesn't exist - skip with warning
		return []CopyResult{{
			Source:     sourcePath,
			Skipped:    true,
			SkipReason: "source does not exist",
		}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat source: %w", err)
	}

	if info.IsDir() || isExplicitDir {
		// Copy directory recursively
		result := c.copyDir(sourcePath, destPath)
		results = append(results, result)
	} else {
		// Copy single file
		result := c.copyPath(sourcePath, destPath)
		results = append(results, result)
	}

	return results, nil
}

// copyPath copies a file or directory
func (c *Copier) copyPath(src, dst string) CopyResult {
	info, err := os.Stat(src)
	if err != nil {
		return CopyResult{Source: src, Destination: dst, Error: err}
	}

	if info.IsDir() {
		return c.copyDir(src, dst)
	}
	return c.copyFile(src, dst)
}

// copyFile copies a single file
func (c *Copier) copyFile(src, dst string) CopyResult {
	result := CopyResult{
		Source:      src,
		Destination: dst,
		IsDir:       false,
	}

	// Check if destination exists
	if _, err := os.Stat(dst); err == nil && !c.overwrite {
		result.Skipped = true
		result.SkipReason = "destination already exists"
		return result
	}

	// Ensure parent directory exists
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		result.Error = fmt.Errorf("failed to create parent directory: %w", err)
		return result
	}

	// Open source file
	srcFile, err := os.Open(src)
	if err != nil {
		result.Error = fmt.Errorf("failed to open source: %w", err)
		return result
	}
	defer srcFile.Close()

	// Get source file info for permissions
	srcInfo, err := srcFile.Stat()
	if err != nil {
		result.Error = fmt.Errorf("failed to stat source: %w", err)
		return result
	}

	// Create destination file
	dstFile, err := os.OpenFile(dst, os.O_RDWR|os.O_CREATE|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		result.Error = fmt.Errorf("failed to create destination: %w", err)
		return result
	}
	defer dstFile.Close()

	// Copy contents
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		result.Error = fmt.Errorf("failed to copy contents: %w", err)
		return result
	}

	return result
}

// copyDir copies a directory recursively
func (c *Copier) copyDir(src, dst string) CopyResult {
	result := CopyResult{
		Source:      src,
		Destination: dst,
		IsDir:       true,
	}

	// Get source info
	srcInfo, err := os.Stat(src)
	if err != nil {
		result.Error = fmt.Errorf("failed to stat source: %w", err)
		return result
	}

	// Create destination directory
	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		result.Error = fmt.Errorf("failed to create destination directory: %w", err)
		return result
	}

	// Read source directory
	entries, err := os.ReadDir(src)
	if err != nil {
		result.Error = fmt.Errorf("failed to read source directory: %w", err)
		return result
	}

	// Copy each entry
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		var copyErr error
		if entry.IsDir() {
			copyResult := c.copyDir(srcPath, dstPath)
			copyErr = copyResult.Error
		} else {
			copyResult := c.copyFile(srcPath, dstPath)
			copyErr = copyResult.Error
		}

		if copyErr != nil {
			result.Error = fmt.Errorf("failed to copy %s: %w", entry.Name(), copyErr)
			return result
		}
	}

	return result
}

// DryRun lists what would be copied without actually copying
func (c *Copier) DryRun(patterns []string) ([]CopyResult, error) {
	var results []CopyResult

	for _, pattern := range patterns {
		patternResults, err := c.dryRunPattern(pattern)
		if err != nil {
			return results, fmt.Errorf("failed to analyze pattern %q: %w", pattern, err)
		}
		results = append(results, patternResults...)
	}

	return results, nil
}

// dryRunPattern analyzes a single pattern for dry run
func (c *Copier) dryRunPattern(pattern string) ([]CopyResult, error) {
	var results []CopyResult

	sourcePath := filepath.Join(c.sourceRoot, pattern)
	destPath := filepath.Join(c.destRoot, pattern)

	// Check if pattern ends with / (directory indicator)
	isExplicitDir := strings.HasSuffix(pattern, "/") || strings.HasSuffix(pattern, string(filepath.Separator))

	// Check if pattern contains glob characters
	if strings.ContainsAny(pattern, "*?[") {
		matches, err := filepath.Glob(sourcePath)
		if err != nil {
			return nil, fmt.Errorf("invalid glob pattern: %w", err)
		}

		for _, match := range matches {
			relPath, err := filepath.Rel(c.sourceRoot, match)
			if err != nil {
				return nil, fmt.Errorf("failed to get relative path: %w", err)
			}

			info, err := os.Stat(match)
			if err != nil {
				continue
			}

			result := CopyResult{
				Source:      match,
				Destination: filepath.Join(c.destRoot, relPath),
				IsDir:       info.IsDir(),
			}

			// Check if destination exists
			if _, err := os.Stat(result.Destination); err == nil && !c.overwrite {
				result.Skipped = true
				result.SkipReason = "destination already exists"
			}

			results = append(results, result)
		}
		return results, nil
	}

	// Check source path
	info, err := os.Stat(sourcePath)
	if os.IsNotExist(err) {
		return []CopyResult{{
			Source:     sourcePath,
			Skipped:    true,
			SkipReason: "source does not exist",
		}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat source: %w", err)
	}

	result := CopyResult{
		Source:      sourcePath,
		Destination: destPath,
		IsDir:       info.IsDir() || isExplicitDir,
	}

	// Check if destination exists
	if _, err := os.Stat(destPath); err == nil && !c.overwrite {
		result.Skipped = true
		result.SkipReason = "destination already exists"
	}

	return []CopyResult{result}, nil
}

// CopyFileContents copies the contents of src to dst
func CopyFileContents(src, dst string) error {
	copier := NewCopier(filepath.Dir(src), filepath.Dir(dst), true)
	result := copier.copyFile(src, dst)
	return result.Error
}

// EnsureDir creates a directory if it doesn't exist
func EnsureDir(path string) error {
	return os.MkdirAll(path, 0755)
}

// Exists checks if a path exists
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsDir checks if a path is a directory
func IsDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// RemoveDir removes a directory and all its contents
func RemoveDir(path string) error {
	return os.RemoveAll(path)
}
