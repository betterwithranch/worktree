package env

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantKey   string
		wantValue string
		wantOK    bool
	}{
		{
			name:      "simple key=value",
			line:      "FOO=bar",
			wantKey:   "FOO",
			wantValue: "bar",
			wantOK:    true,
		},
		{
			name:      "value with spaces",
			line:      "FOO=bar baz",
			wantKey:   "FOO",
			wantValue: "bar baz",
			wantOK:    true,
		},
		{
			name:      "double quoted value",
			line:      `FOO="bar baz"`,
			wantKey:   "FOO",
			wantValue: "bar baz",
			wantOK:    true,
		},
		{
			name:      "single quoted value",
			line:      `FOO='bar baz'`,
			wantKey:   "FOO",
			wantValue: "bar baz",
			wantOK:    true,
		},
		{
			name:      "empty value",
			line:      "FOO=",
			wantKey:   "FOO",
			wantValue: "",
			wantOK:    true,
		},
		{
			name:      "export prefix",
			line:      "export FOO=bar",
			wantKey:   "FOO",
			wantValue: "bar",
			wantOK:    true,
		},
		{
			name:      "value with equals sign",
			line:      `DATABASE_URL="postgres://user:pass@host/db?sslmode=require"`,
			wantKey:   "DATABASE_URL",
			wantValue: "postgres://user:pass@host/db?sslmode=require",
			wantOK:    true,
		},
		{
			name:      "key with underscore",
			line:      "MY_VAR_NAME=value",
			wantKey:   "MY_VAR_NAME",
			wantValue: "value",
			wantOK:    true,
		},
		{
			name:      "inline comment unquoted",
			line:      "FOO=bar # this is a comment",
			wantKey:   "FOO",
			wantValue: "bar",
			wantOK:    true,
		},
		{
			name:      "escaped quote in double quotes",
			line:      `FOO="bar \"baz\""`,
			wantKey:   "FOO",
			wantValue: `bar "baz"`,
			wantOK:    true,
		},
		{
			name:   "no equals sign",
			line:   "FOO",
			wantOK: false,
		},
		{
			name:   "invalid key starts with number",
			line:   "1FOO=bar",
			wantOK: false,
		},
		{
			name:      "numeric value",
			line:      "PORT=5432",
			wantKey:   "PORT",
			wantValue: "5432",
			wantOK:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, value, ok := parseLine(tt.line)
			if ok != tt.wantOK {
				t.Errorf("parseLine(%q) ok = %v, want %v", tt.line, ok, tt.wantOK)
			}
			if ok {
				if key != tt.wantKey {
					t.Errorf("parseLine(%q) key = %q, want %q", tt.line, key, tt.wantKey)
				}
				if value != tt.wantValue {
					t.Errorf("parseLine(%q) value = %q, want %q", tt.line, value, tt.wantValue)
				}
			}
		})
	}
}

func TestLoad(t *testing.T) {
	// Create a temp file with env content
	content := `# Database config
DB_HOST=localhost
DB_PORT=5432
DB_NAME=myapp

# Redis
REDIS_URL="redis://localhost:6379"
export API_KEY=secret123
`
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	f, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	tests := []struct {
		key   string
		want  string
		found bool
	}{
		{"DB_HOST", "localhost", true},
		{"DB_PORT", "5432", true},
		{"DB_NAME", "myapp", true},
		{"REDIS_URL", "redis://localhost:6379", true},
		{"API_KEY", "secret123", true},
		{"NONEXISTENT", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			got, ok := f.Get(tt.key)
			if ok != tt.found {
				t.Errorf("Get(%q) found = %v, want %v", tt.key, ok, tt.found)
			}
			if got != tt.want {
				t.Errorf("Get(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestLoadNonExistent(t *testing.T) {
	f, err := Load("/nonexistent/path/.env")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	// Should return empty file
	if len(f.All()) != 0 {
		t.Errorf("expected empty file, got %d vars", len(f.All()))
	}
}

func TestFile_SetAndGet(t *testing.T) {
	f := NewFile("")

	// Set a new value
	f.Set("FOO", "bar")
	got, ok := f.Get("FOO")
	if !ok || got != "bar" {
		t.Errorf("Get(FOO) = %q, %v; want 'bar', true", got, ok)
	}

	// Update existing value
	f.Set("FOO", "baz")
	got, ok = f.Get("FOO")
	if !ok || got != "baz" {
		t.Errorf("Get(FOO) after update = %q, %v; want 'baz', true", got, ok)
	}

	// Keys should not be duplicated
	if len(f.Keys()) != 1 {
		t.Errorf("Keys() length = %d, want 1", len(f.Keys()))
	}
}

func TestFile_Delete(t *testing.T) {
	f := NewFile("")
	f.Set("FOO", "bar")
	f.Set("BAZ", "qux")

	f.Delete("FOO")

	_, ok := f.Get("FOO")
	if ok {
		t.Error("Get(FOO) should return false after Delete")
	}

	// BAZ should still exist
	got, ok := f.Get("BAZ")
	if !ok || got != "qux" {
		t.Errorf("Get(BAZ) = %q, %v; want 'qux', true", got, ok)
	}

	// Keys should be updated
	keys := f.Keys()
	if len(keys) != 1 || keys[0] != "BAZ" {
		t.Errorf("Keys() = %v, want [BAZ]", keys)
	}
}

func TestFile_Save(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.local")

	f := NewFile(path)
	f.Set("DB_PORT", "5433")
	f.Set("REDIS_PORT", "6380")
	f.Set("COMPLEX_VALUE", "has spaces and = signs")

	if err := f.Save(); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	// Load it back
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	// Compare
	for _, key := range f.Keys() {
		want, _ := f.Get(key)
		got, ok := loaded.Get(key)
		if !ok {
			t.Errorf("loaded file missing key %q", key)
			continue
		}
		if got != want {
			t.Errorf("loaded Get(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestFile_SaveCreatesDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subdir", "nested", ".env")

	f := NewFile(path)
	f.Set("FOO", "bar")

	if err := f.Save(); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Error("Save() did not create file")
	}
}

func TestFile_Merge(t *testing.T) {
	f1 := NewFile("")
	f1.Set("A", "1")
	f1.Set("B", "2")

	f2 := NewFile("")
	f2.Set("B", "changed")
	f2.Set("C", "3")

	// Merge without overwrite
	f1.Merge(f2, false)
	if got, _ := f1.Get("B"); got != "2" {
		t.Errorf("Merge without overwrite: B = %q, want '2'", got)
	}
	if got, _ := f1.Get("C"); got != "3" {
		t.Errorf("Merge: C = %q, want '3'", got)
	}

	// Merge with overwrite
	f3 := NewFile("")
	f3.Set("A", "1")
	f3.Set("B", "2")
	f3.Merge(f2, true)
	if got, _ := f3.Get("B"); got != "changed" {
		t.Errorf("Merge with overwrite: B = %q, want 'changed'", got)
	}
}

func TestLoadMultiple(t *testing.T) {
	dir := t.TempDir()

	// Create .env
	env1 := filepath.Join(dir, ".env")
	os.WriteFile(env1, []byte("A=1\nB=2\n"), 0644)

	// Create .env.local (overrides)
	env2 := filepath.Join(dir, ".env.local")
	os.WriteFile(env2, []byte("B=overridden\nC=3\n"), 0644)

	f, err := LoadMultiple([]string{env1, env2})
	if err != nil {
		t.Fatalf("LoadMultiple() error: %v", err)
	}

	want := map[string]string{
		"A": "1",
		"B": "overridden",
		"C": "3",
	}

	got := f.All()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadMultiple() = %v, want %v", got, want)
	}
}

func TestFile_String(t *testing.T) {
	f := NewFile("")
	f.Set("FOO", "bar")
	f.Set("BAZ", "qux")

	s := f.String()
	if s != "FOO=bar\nBAZ=qux\n" {
		t.Errorf("String() = %q, want 'FOO=bar\\nBAZ=qux\\n'", s)
	}
}

func TestFile_Keys_Order(t *testing.T) {
	f := NewFile("")
	f.Set("THIRD", "3")
	f.Set("FIRST", "1")
	f.Set("SECOND", "2")

	keys := f.Keys()
	want := []string{"THIRD", "FIRST", "SECOND"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("Keys() = %v, want %v (insertion order)", keys, want)
	}
}

func TestFile_SortedKeys(t *testing.T) {
	f := NewFile("")
	f.Set("THIRD", "3")
	f.Set("FIRST", "1")
	f.Set("SECOND", "2")

	keys := f.SortedKeys()
	want := []string{"FIRST", "SECOND", "THIRD"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("SortedKeys() = %v, want %v", keys, want)
	}
}

func TestFormatLine(t *testing.T) {
	tests := []struct {
		key   string
		value string
		want  string
	}{
		{"FOO", "bar", "FOO=bar"},
		{"FOO", "bar baz", `FOO="bar baz"`},
		{"FOO", "", "FOO="},
		{"FOO", `bar"baz`, `FOO="bar\"baz"`},
		{"FOO", "has=equals", `FOO="has=equals"`},
		{"FOO", "has#hash", `FOO="has#hash"`},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got := formatLine(tt.key, tt.value)
			if got != tt.want {
				t.Errorf("formatLine(%q, %q) = %q, want %q", tt.key, tt.value, got, tt.want)
			}
		})
	}
}

func TestIsValidKey(t *testing.T) {
	valid := []string{"FOO", "foo", "FOO_BAR", "_FOO", "foo123", "FOO_123_BAR"}
	invalid := []string{"", "123FOO", "FOO-BAR", "FOO.BAR", "FOO BAR"}

	for _, k := range valid {
		if !isValidKey(k) {
			t.Errorf("isValidKey(%q) = false, want true", k)
		}
	}

	for _, k := range invalid {
		if isValidKey(k) {
			t.Errorf("isValidKey(%q) = true, want false", k)
		}
	}
}

func TestSaveFilePermissions(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "env-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create and save an env file
	envPath := filepath.Join(tmpDir, ".env.local")
	f := NewFile(envPath)
	f.Set("SECRET", "supersecret")

	if err := f.Save(); err != nil {
		t.Fatalf("failed to save env file: %v", err)
	}

	// Check file permissions
	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatalf("failed to stat env file: %v", err)
	}

	// File should have 0600 permissions (owner read/write only)
	expectedMode := os.FileMode(0600)
	actualMode := info.Mode().Perm()
	if actualMode != expectedMode {
		t.Errorf("expected file permissions %o, got %o", expectedMode, actualMode)
	}
}
