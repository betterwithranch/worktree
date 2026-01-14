package docker

import (
	"context"
)

// Container represents a Docker container
type Container struct {
	ID     string
	Name   string
	Image  string
	Status string
	State  string // running, exited, etc.
}

// Network represents a Docker network
type Network struct {
	ID   string
	Name string
}

// Volume represents a Docker volume
type Volume struct {
	Name       string
	Mountpoint string
}

// ContainerManager manages Docker containers
type ContainerManager interface {
	// List returns all containers matching the filter
	List(ctx context.Context, filter ContainerFilter) ([]Container, error)

	// Stop stops a container
	Stop(ctx context.Context, containerID string, timeout int) error

	// Remove removes a container
	Remove(ctx context.Context, containerID string, force bool) error

	// StopAndRemove stops and removes a container
	StopAndRemove(ctx context.Context, containerID string) error
}

// ContainerFilter defines criteria for filtering containers
type ContainerFilter struct {
	// NamePattern is a regex pattern to match container names
	NamePattern string
	// All includes stopped containers when true
	All bool
	// Labels filters by container labels
	Labels map[string]string
}

// NetworkManager manages Docker networks
type NetworkManager interface {
	// List returns all networks matching the filter
	List(ctx context.Context, filter NetworkFilter) ([]Network, error)

	// Remove removes a network
	Remove(ctx context.Context, networkID string) error
}

// NetworkFilter defines criteria for filtering networks
type NetworkFilter struct {
	// NamePattern is a regex pattern to match network names
	NamePattern string
}

// VolumeManager manages Docker volumes
type VolumeManager interface {
	// List returns all volumes matching the filter
	List(ctx context.Context, filter VolumeFilter) ([]Volume, error)

	// Remove removes a volume
	Remove(ctx context.Context, volumeName string, force bool) error
}

// VolumeFilter defines criteria for filtering volumes
type VolumeFilter struct {
	// NamePattern is a regex pattern to match volume names
	NamePattern string
}

// ComposeManager manages Docker Compose operations
type ComposeManager interface {
	// Down stops and removes containers for a compose project
	Down(ctx context.Context, projectName string, removeVolumes bool) error

	// IsRunning checks if a compose project has running containers
	IsRunning(ctx context.Context, projectName string) (bool, error)
}

// Client combines all Docker management capabilities
type Client interface {
	// Container operations
	ListContainers(ctx context.Context, filter ContainerFilter) ([]Container, error)
	StopContainer(ctx context.Context, containerID string, timeout int) error
	RemoveContainer(ctx context.Context, containerID string, force bool) error
	StopAndRemoveContainer(ctx context.Context, containerID string) error

	// Network operations
	ListNetworks(ctx context.Context, filter NetworkFilter) ([]Network, error)
	RemoveNetwork(ctx context.Context, networkID string) error

	// Volume operations
	ListVolumes(ctx context.Context, filter VolumeFilter) ([]Volume, error)
	RemoveVolume(ctx context.Context, volumeName string, force bool) error

	// Compose operations
	ComposeDown(ctx context.Context, projectName string, removeVolumes bool) error
	IsComposeRunning(ctx context.Context, projectName string) (bool, error)

	// IsAvailable checks if Docker is available and running
	IsAvailable(ctx context.Context) bool
}
