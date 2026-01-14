package ports

import (
	"context"
	"time"
)

// Reservation represents a port reservation for a worktree
type Reservation struct {
	WorktreeID   int       `json:"worktree_id"`
	ProjectName  string    `json:"project_name"`
	ProjectPath  string    `json:"project_path"`
	CreatedAt    time.Time `json:"created_at"`
	LastVerified time.Time `json:"last_verified,omitempty"`
}

// PortAllocation represents port allocations for a service
type PortAllocation struct {
	ServiceName string
	EnvVar      string
	Ports       []int // One or more ports depending on port_count
}

// PortChecker checks if a port is available
type PortChecker interface {
	// IsAvailable checks if a port is available for use
	IsAvailable(ctx context.Context, port int) bool
	// CheckAll checks if all ports are available, returns first unavailable port or 0
	CheckAll(ctx context.Context, ports []int) int
}

// ReservationStore manages port reservations
type ReservationStore interface {
	// Load reads reservations from storage
	Load(ctx context.Context) ([]Reservation, error)
	// Save writes reservations to storage
	Save(ctx context.Context, reservations []Reservation) error
	// Reserve creates a new reservation
	Reserve(ctx context.Context, reservation Reservation) error
	// Release removes a reservation
	Release(ctx context.Context, projectName string, worktreeID int) error
	// Find finds a reservation by project and ID
	Find(ctx context.Context, projectName string, worktreeID int) (*Reservation, error)
	// FindByProject finds all reservations for a project
	FindByProject(ctx context.Context, projectName string) ([]Reservation, error)
	// NextAvailable finds the next available worktree ID for a project
	NextAvailable(ctx context.Context, projectName string, maxWorktrees int) (int, error)
	// Cleanup removes stale reservations
	Cleanup(ctx context.Context) (int, error)
}

// Calculator computes port numbers based on configuration
type Calculator interface {
	// Calculate computes port allocations for a given worktree ID
	Calculate(worktreeID int) []PortAllocation
	// CalculateForService computes ports for a specific service
	CalculateForService(worktreeID int, serviceName string) (*PortAllocation, error)
}
