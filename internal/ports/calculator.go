package ports

import (
	"fmt"

	"github.com/craigisrael/worktree-cli/internal/config"
)

// ServiceCalculator implements the Calculator interface for port calculations
type ServiceCalculator struct {
	services   []config.Service
	serviceMap map[string]*config.Service // indexed lookup for O(1) access
}

// NewCalculator creates a new port calculator from config services
func NewCalculator(services []config.Service) *ServiceCalculator {
	// Build indexed map for O(1) lookups
	serviceMap := make(map[string]*config.Service, len(services))
	for i := range services {
		serviceMap[services[i].Name] = &services[i]
	}
	return &ServiceCalculator{
		services:   services,
		serviceMap: serviceMap,
	}
}

// Calculate computes port allocations for all services for a given worktree ID
func (c *ServiceCalculator) Calculate(worktreeID int) []PortAllocation {
	allocations := make([]PortAllocation, 0, len(c.services))

	for _, svc := range c.services {
		portCount := svc.GetPortCount()
		ports := make([]int, portCount)

		for i := 0; i < portCount; i++ {
			// Formula: base_port + worktree_id + (i * offset)
			// For multi-port services, additional ports are offset by 1000
			if i == 0 {
				ports[i] = svc.BasePort + worktreeID
			} else {
				// Additional ports get a larger offset to avoid collisions
				ports[i] = svc.BasePort + worktreeID + (i * 1000)
			}
		}

		allocations = append(allocations, PortAllocation{
			ServiceName: svc.Name,
			EnvVar:      svc.EnvVar,
			Ports:       ports,
		})
	}

	return allocations
}

// CalculateForService computes ports for a specific service using O(1) lookup
func (c *ServiceCalculator) CalculateForService(worktreeID int, serviceName string) (*PortAllocation, error) {
	svc, ok := c.serviceMap[serviceName]
	if !ok {
		return nil, fmt.Errorf("service %s not found", serviceName)
	}

	portCount := svc.GetPortCount()
	ports := make([]int, portCount)

	for i := 0; i < portCount; i++ {
		if i == 0 {
			ports[i] = svc.BasePort + worktreeID
		} else {
			ports[i] = svc.BasePort + worktreeID + (i * 1000)
		}
	}

	return &PortAllocation{
		ServiceName: svc.Name,
		EnvVar:      svc.EnvVar,
		Ports:       ports,
	}, nil
}

// GetAllPorts returns a flat list of all ports for a worktree ID
func (c *ServiceCalculator) GetAllPorts(worktreeID int) []int {
	allocations := c.Calculate(worktreeID)
	var ports []int
	for _, alloc := range allocations {
		ports = append(ports, alloc.Ports...)
	}
	return ports
}

// FormatEnvVars returns environment variable assignments for all services
func (c *ServiceCalculator) FormatEnvVars(worktreeID int) map[string]string {
	allocations := c.Calculate(worktreeID)
	envVars := make(map[string]string)

	for _, alloc := range allocations {
		if len(alloc.Ports) == 1 {
			envVars[alloc.EnvVar] = fmt.Sprintf("%d", alloc.Ports[0])
		} else {
			// For multi-port services, use the primary port for the main env var
			envVars[alloc.EnvVar] = fmt.Sprintf("%d", alloc.Ports[0])
			// Additional ports get numbered env vars
			for i := 1; i < len(alloc.Ports); i++ {
				envVars[fmt.Sprintf("%s_%d", alloc.EnvVar, i+1)] = fmt.Sprintf("%d", alloc.Ports[i])
			}
		}
	}

	return envVars
}
