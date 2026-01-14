package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// setupTestRepo creates a temporary git repository for testing
func setupTestRepo(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	// Initialize git repo
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@test.com")
	runGit(t, dir, "config", "user.name", "Test User")

	// Create initial commit
	testFile := filepath.Join(dir, "README.md")
	if err := os.WriteFile(testFile, []byte("# Test\n"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")

	t.Cleanup(func() {
		os.RemoveAll(dir)
	})

	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(output))
	}
}

func TestParseWorktreeList(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []Worktree
	}{
		{
			name: "single main worktree",
			input: `worktree /path/to/main
HEAD abc123
branch refs/heads/main

`,
			expected: []Worktree{
				{Path: "/path/to/main", Branch: "main", Commit: "abc123", IsMain: true},
			},
		},
		{
			name: "main and linked worktree",
			input: `worktree /path/to/main
HEAD abc123
branch refs/heads/main

worktree /path/to/feature
HEAD def456
branch refs/heads/feature-branch

`,
			expected: []Worktree{
				{Path: "/path/to/main", Branch: "main", Commit: "abc123", IsMain: true},
				{Path: "/path/to/feature", Branch: "feature-branch", Commit: "def456", IsMain: false},
			},
		},
		{
			name: "detached HEAD",
			input: `worktree /path/to/main
HEAD abc123
detached

`,
			expected: []Worktree{
				{Path: "/path/to/main", Branch: "(detached)", Commit: "abc123", IsMain: true},
			},
		},
		{
			name: "bare repository",
			input: `worktree /path/to/bare.git
bare

worktree /path/to/linked
HEAD abc123
branch refs/heads/main

`,
			expected: []Worktree{
				{Path: "/path/to/bare.git", Branch: "(bare)", IsMain: true},
				{Path: "/path/to/linked", Branch: "main", Commit: "abc123", IsMain: false},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parseWorktreeList([]byte(tt.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d worktrees, got %d", len(tt.expected), len(result))
			}

			for i, wt := range result {
				exp := tt.expected[i]
				if wt.Path != exp.Path {
					t.Errorf("worktree %d: expected path %q, got %q", i, exp.Path, wt.Path)
				}
				if wt.Branch != exp.Branch {
					t.Errorf("worktree %d: expected branch %q, got %q", i, exp.Branch, wt.Branch)
				}
				if wt.Commit != exp.Commit {
					t.Errorf("worktree %d: expected commit %q, got %q", i, exp.Commit, wt.Commit)
				}
				if wt.IsMain != exp.IsMain {
					t.Errorf("worktree %d: expected IsMain %v, got %v", i, exp.IsMain, wt.IsMain)
				}
			}
		})
	}
}

func TestGitWorktreeManager_List(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)

	worktrees, err := mgr.List(ctx)
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}

	if len(worktrees) != 1 {
		t.Fatalf("expected 1 worktree, got %d", len(worktrees))
	}

	if !worktrees[0].IsMain {
		t.Error("expected first worktree to be main")
	}

	if worktrees[0].Branch != "master" && worktrees[0].Branch != "main" {
		t.Errorf("expected branch 'master' or 'main', got %q", worktrees[0].Branch)
	}
}

func TestGitWorktreeManager_Add(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)

	// Create a new worktree with a new branch
	worktreePath := filepath.Join(filepath.Dir(dir), "test-worktree")
	t.Cleanup(func() {
		os.RemoveAll(worktreePath)
	})

	err := mgr.Add(ctx, worktreePath, "feature-test", "")
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	// Verify worktree was created
	worktrees, err := mgr.List(ctx)
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}

	if len(worktrees) != 2 {
		t.Fatalf("expected 2 worktrees after Add, got %d", len(worktrees))
	}

	// Find the new worktree
	var found bool
	for _, wt := range worktrees {
		if wt.Branch == "feature-test" {
			found = true
			if wt.IsMain {
				t.Error("new worktree should not be main")
			}
			break
		}
	}

	if !found {
		t.Error("new worktree with branch 'feature-test' not found")
	}
}

func TestGitWorktreeManager_Remove(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)

	// Create a worktree to remove
	worktreePath := filepath.Join(filepath.Dir(dir), "test-worktree-remove")
	t.Cleanup(func() {
		os.RemoveAll(worktreePath)
	})

	err := mgr.Add(ctx, worktreePath, "feature-remove", "")
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	// Remove the worktree
	err = mgr.Remove(ctx, worktreePath, false)
	if err != nil {
		t.Fatalf("Remove() error: %v", err)
	}

	// Verify worktree was removed
	worktrees, err := mgr.List(ctx)
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}

	if len(worktrees) != 1 {
		t.Errorf("expected 1 worktree after Remove, got %d", len(worktrees))
	}
}

func TestGitWorktreeManager_GetMainWorktree(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)

	main, err := mgr.GetMainWorktree(ctx)
	if err != nil {
		t.Fatalf("GetMainWorktree() error: %v", err)
	}

	if !main.IsMain {
		t.Error("expected IsMain to be true")
	}

	// Resolve symlinks for comparison (macOS /var -> /private/var)
	absDir, _ := filepath.EvalSymlinks(dir)
	absMain, _ := filepath.EvalSymlinks(main.Path)
	if absDir != absMain {
		t.Errorf("expected main path %q, got %q", absDir, absMain)
	}
}

func TestGitWorktreeManager_GetCurrentBranch(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)

	branch, err := mgr.GetCurrentBranch(ctx)
	if err != nil {
		t.Fatalf("GetCurrentBranch() error: %v", err)
	}

	// Default branch is either 'master' or 'main' depending on git version
	if branch != "master" && branch != "main" {
		t.Errorf("expected 'master' or 'main', got %q", branch)
	}
}

func TestGitWorktreeManager_IsGitRepo(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	mgr := NewWorktreeManager(dir)
	if !mgr.IsGitRepo(ctx) {
		t.Error("expected IsGitRepo() to return true for git repo")
	}

	// Test non-git directory
	tempDir, _ := os.MkdirTemp("", "not-git-*")
	defer os.RemoveAll(tempDir)

	nonGitMgr := NewWorktreeManager(tempDir)
	if nonGitMgr.IsGitRepo(ctx) {
		t.Error("expected IsGitRepo() to return false for non-git directory")
	}
}

func TestGitWorktreeManager_GetRepoRoot(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	// Create a subdirectory and run from there
	subDir := filepath.Join(dir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subdir: %v", err)
	}

	mgr := NewWorktreeManager(subDir)
	root, err := mgr.GetRepoRoot(ctx)
	if err != nil {
		t.Fatalf("GetRepoRoot() error: %v", err)
	}

	// Resolve symlinks for comparison (macOS /var -> /private/var)
	absDir, _ := filepath.EvalSymlinks(dir)
	if root != absDir {
		t.Errorf("expected root %q, got %q", absDir, root)
	}
}

func TestGitBranchManager_Exists(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	branchMgr := NewBranchManager(dir)
	wtMgr := NewWorktreeManager(dir)

	// Get the actual default branch name
	defaultBranch, err := wtMgr.GetCurrentBranch(ctx)
	if err != nil {
		t.Fatalf("GetCurrentBranch() error: %v", err)
	}

	// Check default branch exists
	exists, err := branchMgr.Exists(ctx, defaultBranch)
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if !exists {
		t.Errorf("expected default branch %q to exist", defaultBranch)
	}

	// Check non-existent branch
	exists, err = branchMgr.Exists(ctx, "non-existent-branch")
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if exists {
		t.Error("expected non-existent branch to not exist")
	}
}

func TestGitBranchManager_Create(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	branchMgr := NewBranchManager(dir)

	// Create a new branch
	err := branchMgr.Create(ctx, "new-feature", "")
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	// Verify branch was created
	exists, err := branchMgr.Exists(ctx, "new-feature")
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if !exists {
		t.Error("expected new branch to exist after Create")
	}
}

func TestGitBranchManager_Delete(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	branchMgr := NewBranchManager(dir)

	// Create and then delete a branch
	err := branchMgr.Create(ctx, "to-delete", "")
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	err = branchMgr.Delete(ctx, "to-delete", false)
	if err != nil {
		t.Fatalf("Delete() error: %v", err)
	}

	// Verify branch was deleted
	exists, err := branchMgr.Exists(ctx, "to-delete")
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if exists {
		t.Error("expected branch to not exist after Delete")
	}
}

func TestIsMainWorktree(t *testing.T) {
	dir := setupTestRepo(t)
	ctx := context.Background()

	// Resolve symlinks for the test dir (macOS /var -> /private/var)
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks() error: %v", err)
	}

	isMain, err := IsMainWorktree(ctx, resolvedDir)
	if err != nil {
		t.Fatalf("IsMainWorktree() error: %v", err)
	}

	if !isMain {
		t.Error("expected main repo directory to be main worktree")
	}

	// Create a linked worktree and test it
	mgr := NewWorktreeManager(dir)
	worktreePath := filepath.Join(filepath.Dir(dir), "linked-worktree")
	t.Cleanup(func() {
		os.RemoveAll(worktreePath)
	})

	err = mgr.Add(ctx, worktreePath, "linked-branch", "")
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	// Resolve symlinks for the linked worktree path
	resolvedWorktree, err := filepath.EvalSymlinks(worktreePath)
	if err != nil {
		t.Fatalf("EvalSymlinks() error: %v", err)
	}

	isMain, err = IsMainWorktree(ctx, resolvedWorktree)
	if err != nil {
		t.Fatalf("IsMainWorktree() error for linked worktree: %v", err)
	}

	if isMain {
		t.Error("expected linked worktree to not be main")
	}
}
