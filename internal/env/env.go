package env

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// File represents an environment file (.env)
type File struct {
	// Path is the path to the env file
	Path string

	// vars holds the parsed environment variables
	vars map[string]string

	// order preserves the original order of variables
	order []string

	// comments preserves comments and empty lines by line number
	comments map[int]string
}

// NewFile creates a new empty env file
func NewFile(path string) *File {
	return &File{
		Path:     path,
		vars:     make(map[string]string),
		order:    []string{},
		comments: make(map[int]string),
	}
}

// Load reads and parses an environment file
func Load(path string) (*File, error) {
	f := NewFile(path)

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return empty file if it doesn't exist
			return f, nil
		}
		return nil, fmt.Errorf("failed to open env file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		line := scanner.Text()
		lineNum++

		// Skip empty lines and comments but preserve them
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			f.comments[lineNum] = line
			continue
		}

		// Parse KEY=value
		key, value, ok := parseLine(line)
		if ok {
			f.vars[key] = value
			f.order = append(f.order, key)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read env file: %w", err)
	}

	return f, nil
}

// parseLine parses a single line from an env file
// Supports: KEY=value, KEY="value", KEY='value', export KEY=value
func parseLine(line string) (key, value string, ok bool) {
	// Remove 'export ' prefix if present
	line = strings.TrimPrefix(line, "export ")
	line = strings.TrimSpace(line)

	// Find the first '=' sign
	idx := strings.Index(line, "=")
	if idx == -1 {
		return "", "", false
	}

	key = strings.TrimSpace(line[:idx])
	value = line[idx+1:]

	// Validate key (alphanumeric and underscore)
	if !isValidKey(key) {
		return "", "", false
	}

	// Handle quoted values
	value = unquote(value)

	return key, value, true
}

// isValidKey checks if a key is a valid env variable name
func isValidKey(key string) bool {
	if key == "" {
		return false
	}
	matched, _ := regexp.MatchString(`^[a-zA-Z_][a-zA-Z0-9_]*$`, key)
	return matched
}

// unquote removes surrounding quotes from a value
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return s
	}

	// Double quotes
	if s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
		// Handle escape sequences
		s = strings.ReplaceAll(s, `\"`, `"`)
		s = strings.ReplaceAll(s, `\\`, `\`)
		return s
	}

	// Single quotes (no escape processing)
	if s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1]
	}

	// Unquoted value - strip inline comments
	if idx := strings.Index(s, " #"); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}

	return s
}

// Get returns the value of an environment variable
func (f *File) Get(key string) (string, bool) {
	val, ok := f.vars[key]
	return val, ok
}

// Set sets or updates an environment variable
func (f *File) Set(key, value string) {
	if _, exists := f.vars[key]; !exists {
		f.order = append(f.order, key)
	}
	f.vars[key] = value
}

// Delete removes an environment variable
func (f *File) Delete(key string) {
	delete(f.vars, key)
	// Remove from order
	for i, k := range f.order {
		if k == key {
			f.order = append(f.order[:i], f.order[i+1:]...)
			break
		}
	}
}

// All returns all environment variables as a map
func (f *File) All() map[string]string {
	result := make(map[string]string, len(f.vars))
	for k, v := range f.vars {
		result[k] = v
	}
	return result
}

// Keys returns all keys in their original order
func (f *File) Keys() []string {
	result := make([]string, len(f.order))
	copy(result, f.order)
	return result
}

// Save writes the environment file to disk
func (f *File) Save() error {
	return f.SaveTo(f.Path)
}

// SaveTo writes the environment file to a specific path
func (f *File) SaveTo(path string) error {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Create file with restricted permissions (0600) since env files may contain secrets
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to create env file: %w", err)
	}
	defer file.Close()

	// Write variables in order
	for _, key := range f.order {
		value := f.vars[key]
		line := formatLine(key, value)
		if _, err := fmt.Fprintln(file, line); err != nil {
			return fmt.Errorf("failed to write env file: %w", err)
		}
	}

	return nil
}

// formatLine formats a key-value pair for writing
func formatLine(key, value string) string {
	// Quote value if it contains special characters
	needsQuoting := strings.ContainsAny(value, " \t\n\r\"'#$\\") ||
		strings.Contains(value, "=")

	if needsQuoting {
		// Escape backslashes and double quotes
		escaped := strings.ReplaceAll(value, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		return fmt.Sprintf(`%s="%s"`, key, escaped)
	}

	return fmt.Sprintf("%s=%s", key, value)
}

// Merge merges variables from another file into this one
// Existing values are not overwritten unless overwrite is true
func (f *File) Merge(other *File, overwrite bool) {
	for _, key := range other.order {
		value := other.vars[key]
		if _, exists := f.vars[key]; !exists || overwrite {
			f.Set(key, value)
		}
	}
}

// LoadMultiple loads and merges multiple env files
// Files are processed in order; later files override earlier ones
func LoadMultiple(paths []string) (*File, error) {
	result := NewFile("")
	if len(paths) > 0 {
		result.Path = paths[len(paths)-1]
	}

	for _, path := range paths {
		f, err := Load(path)
		if err != nil {
			return nil, fmt.Errorf("failed to load %s: %w", path, err)
		}
		result.Merge(f, true)
	}

	return result, nil
}

// String returns the env file contents as a string
func (f *File) String() string {
	var sb strings.Builder
	for _, key := range f.order {
		value := f.vars[key]
		line := formatLine(key, value)
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	return sb.String()
}

// SortedKeys returns all keys in alphabetical order
func (f *File) SortedKeys() []string {
	keys := f.Keys()
	sort.Strings(keys)
	return keys
}
