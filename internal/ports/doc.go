// Package ports handles port allocation and reservation for worktrees.
//
// Each worktree gets a unique ID (1-100 by default) which is used to calculate
// port offsets for services, ensuring no port conflicts between worktrees.
//
// Port Calculation
//
// Ports are calculated using the formula: base_port + worktree_id
//
// For example, with worktree ID 2:
//   - app (base 3000): 3000 + 2 = 3002
//   - postgres (base 5432): 5432 + 2 = 5434
//   - redis (base 6379): 6379 + 2 = 6381
//
// For services requiring multiple ports, additional ports use offsets of 1000:
//   - First port: base_port + worktree_id
//   - Second port: base_port + worktree_id + 1000
//   - Third port: base_port + worktree_id + 2000
//
// Reservation Store
//
// The FileReservationStore persists port reservations to a JSON file at
// ~/.config/worktree/reservations.json. This enables:
//   - Tracking which worktree IDs are in use
//   - Finding the next available ID
//   - Cleaning up stale reservations
//   - Cross-project reservation management
//
// The store implements in-memory caching to reduce file I/O for repeated
// operations within the same session.
//
// Calculator
//
// The ServiceCalculator computes port allocations for all configured services.
// It maintains an indexed map for O(1) service lookups by name.
package ports
