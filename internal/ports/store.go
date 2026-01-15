package ports

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// FileReservationStore implements ReservationStore using a JSON file
type FileReservationStore struct {
	path   string
	cache  []Reservation // in-memory cache
	loaded bool          // whether cache has been loaded
	dirty  bool          // whether cache has unsaved changes
}

// reservationsFile is the structure of the reservations JSON file
type reservationsFile struct {
	Reservations []Reservation `json:"reservations"`
}

// NewReservationStore creates a new file-based reservation store
// The store will be located at ~/.config/worktree/reservations.json
func NewReservationStore() (*FileReservationStore, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}

	configDir := filepath.Join(homeDir, ".config", "worktree")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config directory: %w", err)
	}

	return &FileReservationStore{
		path: filepath.Join(configDir, "reservations.json"),
	}, nil
}

// NewReservationStoreWithPath creates a store with a custom path (for testing)
func NewReservationStoreWithPath(path string) *FileReservationStore {
	return &FileReservationStore{path: path}
}

// Path returns the path to the reservations file
func (s *FileReservationStore) Path() string {
	return s.path
}

// Load reads reservations from storage, using cache if available
func (s *FileReservationStore) Load(ctx context.Context) ([]Reservation, error) {
	// Return cached data if already loaded
	if s.loaded {
		// Return a copy to prevent external modification
		result := make([]Reservation, len(s.cache))
		copy(result, s.cache)
		return result, nil
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.cache = []Reservation{}
			s.loaded = true
			return []Reservation{}, nil
		}
		return nil, fmt.Errorf("failed to read reservations file: %w", err)
	}

	var file reservationsFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse reservations file: %w", err)
	}

	s.cache = file.Reservations
	s.loaded = true

	// Return a copy to prevent external modification
	result := make([]Reservation, len(s.cache))
	copy(result, s.cache)
	return result, nil
}

// Reload forces a reload from disk, discarding any cached data
func (s *FileReservationStore) Reload(ctx context.Context) ([]Reservation, error) {
	s.loaded = false
	s.dirty = false
	return s.Load(ctx)
}

// Save writes reservations to storage and updates the cache
func (s *FileReservationStore) Save(ctx context.Context, reservations []Reservation) error {
	// Ensure directory exists
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	file := reservationsFile{
		Reservations: reservations,
	}

	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal reservations: %w", err)
	}

	if err := os.WriteFile(s.path, data, 0644); err != nil {
		return fmt.Errorf("failed to write reservations file: %w", err)
	}

	// Update cache after successful write
	s.cache = make([]Reservation, len(reservations))
	copy(s.cache, reservations)
	s.loaded = true
	s.dirty = false

	return nil
}

// IsDirty returns whether there are unsaved changes in the cache
func (s *FileReservationStore) IsDirty() bool {
	return s.dirty
}

// Reserve creates a new reservation
func (s *FileReservationStore) Reserve(ctx context.Context, reservation Reservation) error {
	reservations, err := s.Load(ctx)
	if err != nil {
		return err
	}

	// Check for existing reservation with same project and ID
	for _, r := range reservations {
		if r.ProjectName == reservation.ProjectName && r.WorktreeID == reservation.WorktreeID {
			return fmt.Errorf("reservation already exists for project %s with ID %d", reservation.ProjectName, reservation.WorktreeID)
		}
	}

	// Set timestamps
	now := time.Now()
	reservation.CreatedAt = now
	reservation.LastVerified = now

	reservations = append(reservations, reservation)
	return s.Save(ctx, reservations)
}

// Release removes a reservation
func (s *FileReservationStore) Release(ctx context.Context, projectName string, worktreeID int) error {
	reservations, err := s.Load(ctx)
	if err != nil {
		return err
	}

	var updated []Reservation
	found := false
	for _, r := range reservations {
		if r.ProjectName == projectName && r.WorktreeID == worktreeID {
			found = true
			continue
		}
		updated = append(updated, r)
	}

	if !found {
		return fmt.Errorf("reservation not found for project %s with ID %d", projectName, worktreeID)
	}

	return s.Save(ctx, updated)
}

// Find finds a reservation by project and ID
func (s *FileReservationStore) Find(ctx context.Context, projectName string, worktreeID int) (*Reservation, error) {
	reservations, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}

	for _, r := range reservations {
		if r.ProjectName == projectName && r.WorktreeID == worktreeID {
			return &r, nil
		}
	}

	return nil, nil
}

// FindByProject finds all reservations for a project
func (s *FileReservationStore) FindByProject(ctx context.Context, projectName string) ([]Reservation, error) {
	reservations, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}

	var result []Reservation
	for _, r := range reservations {
		if r.ProjectName == projectName {
			result = append(result, r)
		}
	}

	return result, nil
}

// NextAvailable finds the next available worktree ID for a project
func (s *FileReservationStore) NextAvailable(ctx context.Context, projectName string, maxWorktrees int) (int, error) {
	reservations, err := s.FindByProject(ctx, projectName)
	if err != nil {
		return 0, err
	}

	// Build a set of used IDs
	used := make(map[int]bool)
	for _, r := range reservations {
		used[r.WorktreeID] = true
	}

	// Find first available ID
	for id := 1; id <= maxWorktrees; id++ {
		if !used[id] {
			return id, nil
		}
	}

	return 0, fmt.Errorf("no available worktree IDs (max: %d)", maxWorktrees)
}

// Cleanup removes stale reservations (directories that no longer exist)
func (s *FileReservationStore) Cleanup(ctx context.Context) (int, error) {
	reservations, err := s.Load(ctx)
	if err != nil {
		return 0, err
	}

	var active []Reservation
	removed := 0

	for _, r := range reservations {
		// Check if the project path still exists
		if _, err := os.Stat(r.ProjectPath); os.IsNotExist(err) {
			removed++
			continue
		}
		active = append(active, r)
	}

	if removed > 0 {
		if err := s.Save(ctx, active); err != nil {
			return 0, err
		}
	}

	return removed, nil
}

// UpdateLastVerified updates the last_verified timestamp for a reservation
func (s *FileReservationStore) UpdateLastVerified(ctx context.Context, projectName string, worktreeID int) error {
	reservations, err := s.Load(ctx)
	if err != nil {
		return err
	}

	for i, r := range reservations {
		if r.ProjectName == projectName && r.WorktreeID == worktreeID {
			reservations[i].LastVerified = time.Now()
			return s.Save(ctx, reservations)
		}
	}

	return fmt.Errorf("reservation not found")
}

// GetStale returns reservations that haven't been verified recently
func (s *FileReservationStore) GetStale(ctx context.Context, olderThan time.Duration) ([]Reservation, error) {
	reservations, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}

	cutoff := time.Now().Add(-olderThan)
	var stale []Reservation

	for _, r := range reservations {
		if r.LastVerified.Before(cutoff) {
			stale = append(stale, r)
		}
	}

	return stale, nil
}

// GetUsedIDs returns all worktree IDs currently in use for a project
func (s *FileReservationStore) GetUsedIDs(ctx context.Context, projectName string) ([]int, error) {
	reservations, err := s.FindByProject(ctx, projectName)
	if err != nil {
		return nil, err
	}

	var ids []int
	for _, r := range reservations {
		ids = append(ids, r.WorktreeID)
	}

	sort.Ints(ids)
	return ids, nil
}
