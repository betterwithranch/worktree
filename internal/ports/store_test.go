package ports

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileReservationStore_LoadSave(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)

	ctx := context.Background()

	// Load empty store
	reservations, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("failed to load empty store: %v", err)
	}
	if len(reservations) != 0 {
		t.Errorf("expected 0 reservations, got %d", len(reservations))
	}

	// Save some reservations
	now := time.Now()
	testReservations := []Reservation{
		{
			WorktreeID:   1,
			ProjectName:  "myproject",
			ProjectPath:  "/path/to/project-1",
			CreatedAt:    now,
			LastVerified: now,
		},
		{
			WorktreeID:   2,
			ProjectName:  "myproject",
			ProjectPath:  "/path/to/project-2",
			CreatedAt:    now,
			LastVerified: now,
		},
	}

	if err := store.Save(ctx, testReservations); err != nil {
		t.Fatalf("failed to save reservations: %v", err)
	}

	// Load and verify
	loaded, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("failed to load reservations: %v", err)
	}
	if len(loaded) != 2 {
		t.Errorf("expected 2 reservations, got %d", len(loaded))
	}
}

func TestFileReservationStore_Reserve(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve first ID
	err = store.Reserve(ctx, Reservation{
		WorktreeID:  1,
		ProjectName: "myproject",
		ProjectPath: "/path/to/project-1",
	})
	if err != nil {
		t.Fatalf("failed to reserve: %v", err)
	}

	// Try to reserve same ID again (should fail)
	err = store.Reserve(ctx, Reservation{
		WorktreeID:  1,
		ProjectName: "myproject",
		ProjectPath: "/path/to/another",
	})
	if err == nil {
		t.Error("expected error when reserving duplicate ID")
	}

	// Reserve different ID (should succeed)
	err = store.Reserve(ctx, Reservation{
		WorktreeID:  2,
		ProjectName: "myproject",
		ProjectPath: "/path/to/project-2",
	})
	if err != nil {
		t.Errorf("failed to reserve different ID: %v", err)
	}
}

func TestFileReservationStore_Release(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve
	err = store.Reserve(ctx, Reservation{
		WorktreeID:  1,
		ProjectName: "myproject",
		ProjectPath: "/path/to/project-1",
	})
	if err != nil {
		t.Fatalf("failed to reserve: %v", err)
	}

	// Release
	err = store.Release(ctx, "myproject", 1)
	if err != nil {
		t.Fatalf("failed to release: %v", err)
	}

	// Verify it's gone
	reservations, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("failed to load: %v", err)
	}
	if len(reservations) != 0 {
		t.Errorf("expected 0 reservations after release, got %d", len(reservations))
	}

	// Try to release non-existent (should fail)
	err = store.Release(ctx, "myproject", 99)
	if err == nil {
		t.Error("expected error when releasing non-existent reservation")
	}
}

func TestFileReservationStore_Find(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve
	err = store.Reserve(ctx, Reservation{
		WorktreeID:  5,
		ProjectName: "myproject",
		ProjectPath: "/path/to/project-5",
	})
	if err != nil {
		t.Fatalf("failed to reserve: %v", err)
	}

	// Find existing
	reservation, err := store.Find(ctx, "myproject", 5)
	if err != nil {
		t.Fatalf("failed to find: %v", err)
	}
	if reservation == nil {
		t.Fatal("expected reservation, got nil")
	}
	if reservation.WorktreeID != 5 {
		t.Errorf("expected worktree ID 5, got %d", reservation.WorktreeID)
	}

	// Find non-existent
	reservation, err = store.Find(ctx, "myproject", 99)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reservation != nil {
		t.Error("expected nil for non-existent reservation")
	}
}

func TestFileReservationStore_FindByProject(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve for two projects
	store.Reserve(ctx, Reservation{WorktreeID: 1, ProjectName: "project1", ProjectPath: "/path/to/p1-1"})
	store.Reserve(ctx, Reservation{WorktreeID: 2, ProjectName: "project1", ProjectPath: "/path/to/p1-2"})
	store.Reserve(ctx, Reservation{WorktreeID: 1, ProjectName: "project2", ProjectPath: "/path/to/p2-1"})

	// Find by project
	reservations, err := store.FindByProject(ctx, "project1")
	if err != nil {
		t.Fatalf("failed to find by project: %v", err)
	}
	if len(reservations) != 2 {
		t.Errorf("expected 2 reservations for project1, got %d", len(reservations))
	}
}

func TestFileReservationStore_NextAvailable(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Empty store should return 1
	nextID, err := store.NextAvailable(ctx, "myproject", 100)
	if err != nil {
		t.Fatalf("failed to get next available: %v", err)
	}
	if nextID != 1 {
		t.Errorf("expected next ID 1, got %d", nextID)
	}

	// Reserve IDs 1 and 2
	store.Reserve(ctx, Reservation{WorktreeID: 1, ProjectName: "myproject", ProjectPath: "/path/1"})
	store.Reserve(ctx, Reservation{WorktreeID: 2, ProjectName: "myproject", ProjectPath: "/path/2"})

	// Next should be 3
	nextID, err = store.NextAvailable(ctx, "myproject", 100)
	if err != nil {
		t.Fatalf("failed to get next available: %v", err)
	}
	if nextID != 3 {
		t.Errorf("expected next ID 3, got %d", nextID)
	}

	// Reserve ID 3, but leave gap at 4
	store.Reserve(ctx, Reservation{WorktreeID: 3, ProjectName: "myproject", ProjectPath: "/path/3"})

	// Next should be 4
	nextID, err = store.NextAvailable(ctx, "myproject", 100)
	if err != nil {
		t.Fatalf("failed to get next available: %v", err)
	}
	if nextID != 4 {
		t.Errorf("expected next ID 4, got %d", nextID)
	}
}

func TestFileReservationStore_NextAvailable_MaxReached(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve all IDs 1-3 with max of 3
	store.Reserve(ctx, Reservation{WorktreeID: 1, ProjectName: "myproject", ProjectPath: "/path/1"})
	store.Reserve(ctx, Reservation{WorktreeID: 2, ProjectName: "myproject", ProjectPath: "/path/2"})
	store.Reserve(ctx, Reservation{WorktreeID: 3, ProjectName: "myproject", ProjectPath: "/path/3"})

	// Should fail with max 3
	_, err = store.NextAvailable(ctx, "myproject", 3)
	if err == nil {
		t.Error("expected error when max worktrees reached")
	}
}

func TestFileReservationStore_Cleanup(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a real directory
	realDir := filepath.Join(tmpDir, "real-project")
	if err := os.MkdirAll(realDir, 0755); err != nil {
		t.Fatalf("failed to create real dir: %v", err)
	}

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve one with real path and one with fake path
	store.Reserve(ctx, Reservation{WorktreeID: 1, ProjectName: "myproject", ProjectPath: realDir})
	store.Reserve(ctx, Reservation{WorktreeID: 2, ProjectName: "myproject", ProjectPath: "/nonexistent/path"})

	// Cleanup should remove the stale one
	removed, err := store.Cleanup(ctx)
	if err != nil {
		t.Fatalf("cleanup failed: %v", err)
	}
	if removed != 1 {
		t.Errorf("expected 1 removed, got %d", removed)
	}

	// Verify only real one remains
	reservations, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("failed to load: %v", err)
	}
	if len(reservations) != 1 {
		t.Errorf("expected 1 reservation, got %d", len(reservations))
	}
	if reservations[0].ProjectPath != realDir {
		t.Errorf("expected path %s, got %s", realDir, reservations[0].ProjectPath)
	}
}

func TestFileReservationStore_GetUsedIDs(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "reservations.json")
	store := NewReservationStoreWithPath(storePath)
	ctx := context.Background()

	// Reserve some IDs out of order
	store.Reserve(ctx, Reservation{WorktreeID: 5, ProjectName: "myproject", ProjectPath: "/path/5"})
	store.Reserve(ctx, Reservation{WorktreeID: 2, ProjectName: "myproject", ProjectPath: "/path/2"})
	store.Reserve(ctx, Reservation{WorktreeID: 8, ProjectName: "myproject", ProjectPath: "/path/8"})

	// Get used IDs
	ids, err := store.GetUsedIDs(ctx, "myproject")
	if err != nil {
		t.Fatalf("failed to get used IDs: %v", err)
	}

	// Should be sorted
	expected := []int{2, 5, 8}
	if len(ids) != len(expected) {
		t.Fatalf("expected %d IDs, got %d", len(expected), len(ids))
	}
	for i, id := range ids {
		if id != expected[i] {
			t.Errorf("expected ID[%d]=%d, got %d", i, expected[i], id)
		}
	}
}
