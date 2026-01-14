package ports

import (
	"testing"

	"github.com/craigisrael/worktree-cli/internal/config"
)

func TestCalculator_Calculate(t *testing.T) {
	services := []config.Service{
		{Name: "web", BasePort: 3000, EnvVar: "PORT"},
		{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
		{Name: "redis", BasePort: 6379, EnvVar: "REDIS_PORT"},
	}

	calc := NewCalculator(services)
	allocations := calc.Calculate(5)

	if len(allocations) != 3 {
		t.Fatalf("expected 3 allocations, got %d", len(allocations))
	}

	expected := map[string]int{
		"web":      3005,
		"postgres": 5437,
		"redis":    6384,
	}

	for _, alloc := range allocations {
		expectedPort, ok := expected[alloc.ServiceName]
		if !ok {
			t.Errorf("unexpected service %s", alloc.ServiceName)
			continue
		}
		if len(alloc.Ports) != 1 {
			t.Errorf("expected 1 port for %s, got %d", alloc.ServiceName, len(alloc.Ports))
			continue
		}
		if alloc.Ports[0] != expectedPort {
			t.Errorf("expected port %d for %s, got %d", expectedPort, alloc.ServiceName, alloc.Ports[0])
		}
	}
}

func TestCalculator_MultiPort(t *testing.T) {
	services := []config.Service{
		{Name: "webpack", BasePort: 3035, EnvVar: "WEBPACK_PORT", PortCount: 2},
	}

	calc := NewCalculator(services)
	allocations := calc.Calculate(10)

	if len(allocations) != 1 {
		t.Fatalf("expected 1 allocation, got %d", len(allocations))
	}

	alloc := allocations[0]
	if len(alloc.Ports) != 2 {
		t.Fatalf("expected 2 ports, got %d", len(alloc.Ports))
	}

	// First port: 3035 + 10 = 3045
	if alloc.Ports[0] != 3045 {
		t.Errorf("expected first port 3045, got %d", alloc.Ports[0])
	}

	// Second port: 3035 + 10 + 1000 = 4045
	if alloc.Ports[1] != 4045 {
		t.Errorf("expected second port 4045, got %d", alloc.Ports[1])
	}
}

func TestCalculator_CalculateForService(t *testing.T) {
	services := []config.Service{
		{Name: "web", BasePort: 3000, EnvVar: "PORT"},
		{Name: "postgres", BasePort: 5432, EnvVar: "POSTGRES_PORT"},
	}

	calc := NewCalculator(services)

	// Test existing service
	alloc, err := calc.CalculateForService(7, "postgres")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if alloc.ServiceName != "postgres" {
		t.Errorf("expected service postgres, got %s", alloc.ServiceName)
	}

	if len(alloc.Ports) != 1 || alloc.Ports[0] != 5439 {
		t.Errorf("expected port 5439, got %v", alloc.Ports)
	}

	// Test non-existing service
	_, err = calc.CalculateForService(7, "nonexistent")
	if err == nil {
		t.Error("expected error for non-existing service")
	}
}

func TestCalculator_GetAllPorts(t *testing.T) {
	services := []config.Service{
		{Name: "web", BasePort: 3000, EnvVar: "PORT"},
		{Name: "webpack", BasePort: 3035, EnvVar: "WEBPACK_PORT", PortCount: 2},
	}

	calc := NewCalculator(services)
	ports := calc.GetAllPorts(5)

	// Should have 3 ports total: 1 for web, 2 for webpack
	if len(ports) != 3 {
		t.Fatalf("expected 3 ports, got %d", len(ports))
	}

	// Check the ports
	expected := []int{3005, 3040, 4040}
	for i, port := range ports {
		if port != expected[i] {
			t.Errorf("expected port[%d] to be %d, got %d", i, expected[i], port)
		}
	}
}

func TestCalculator_FormatEnvVars(t *testing.T) {
	services := []config.Service{
		{Name: "web", BasePort: 3000, EnvVar: "PORT"},
		{Name: "webpack", BasePort: 3035, EnvVar: "WEBPACK_PORT", PortCount: 2},
	}

	calc := NewCalculator(services)
	envVars := calc.FormatEnvVars(5)

	// Check single-port service
	if envVars["PORT"] != "3005" {
		t.Errorf("expected PORT=3005, got %s", envVars["PORT"])
	}

	// Check multi-port service
	if envVars["WEBPACK_PORT"] != "3040" {
		t.Errorf("expected WEBPACK_PORT=3040, got %s", envVars["WEBPACK_PORT"])
	}

	if envVars["WEBPACK_PORT_2"] != "4040" {
		t.Errorf("expected WEBPACK_PORT_2=4040, got %s", envVars["WEBPACK_PORT_2"])
	}
}

func TestCalculator_ZeroWorktreeID(t *testing.T) {
	services := []config.Service{
		{Name: "web", BasePort: 3000, EnvVar: "PORT"},
	}

	calc := NewCalculator(services)
	allocations := calc.Calculate(0)

	if len(allocations) != 1 {
		t.Fatalf("expected 1 allocation, got %d", len(allocations))
	}

	// Worktree ID 0 should give base port
	if allocations[0].Ports[0] != 3000 {
		t.Errorf("expected port 3000 for worktree ID 0, got %d", allocations[0].Ports[0])
	}
}
