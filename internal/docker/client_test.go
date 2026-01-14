package docker

import (
	"regexp"
	"testing"
)

func TestParseContainerOutput(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []Container
	}{
		{
			name:     "empty output",
			input:    "",
			expected: []Container{},
		},
		{
			name:  "single container",
			input: `{"ID":"abc123","Names":"myproject-1-web","Image":"nginx","Status":"Up 2 hours","State":"running"}`,
			expected: []Container{
				{ID: "abc123", Name: "myproject-1-web", Image: "nginx", Status: "Up 2 hours", State: "running"},
			},
		},
		{
			name: "multiple containers",
			input: `{"ID":"abc123","Names":"myproject-1-web","Image":"nginx","Status":"Up 2 hours","State":"running"}
{"ID":"def456","Names":"myproject-1-db","Image":"postgres","Status":"Up 3 hours","State":"running"}`,
			expected: []Container{
				{ID: "abc123", Name: "myproject-1-web", Image: "nginx", Status: "Up 2 hours", State: "running"},
				{ID: "def456", Name: "myproject-1-db", Image: "postgres", Status: "Up 3 hours", State: "running"},
			},
		},
		{
			name: "with empty lines",
			input: `{"ID":"abc123","Names":"myproject-1-web","Image":"nginx","Status":"Up 2 hours","State":"running"}

{"ID":"def456","Names":"myproject-1-db","Image":"postgres","Status":"Up 3 hours","State":"running"}
`,
			expected: []Container{
				{ID: "abc123", Name: "myproject-1-web", Image: "nginx", Status: "Up 2 hours", State: "running"},
				{ID: "def456", Name: "myproject-1-db", Image: "postgres", Status: "Up 3 hours", State: "running"},
			},
		},
		{
			name: "with malformed line",
			input: `{"ID":"abc123","Names":"myproject-1-web","Image":"nginx","Status":"Up 2 hours","State":"running"}
not valid json
{"ID":"def456","Names":"myproject-1-db","Image":"postgres","Status":"Up 3 hours","State":"running"}`,
			expected: []Container{
				{ID: "abc123", Name: "myproject-1-web", Image: "nginx", Status: "Up 2 hours", State: "running"},
				{ID: "def456", Name: "myproject-1-db", Image: "postgres", Status: "Up 3 hours", State: "running"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseContainerOutput(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(result) != len(tc.expected) {
				t.Fatalf("expected %d containers, got %d", len(tc.expected), len(result))
			}

			for i, container := range result {
				if container.ID != tc.expected[i].ID {
					t.Errorf("container[%d].ID: expected %s, got %s", i, tc.expected[i].ID, container.ID)
				}
				if container.Name != tc.expected[i].Name {
					t.Errorf("container[%d].Name: expected %s, got %s", i, tc.expected[i].Name, container.Name)
				}
				if container.Image != tc.expected[i].Image {
					t.Errorf("container[%d].Image: expected %s, got %s", i, tc.expected[i].Image, container.Image)
				}
				if container.Status != tc.expected[i].Status {
					t.Errorf("container[%d].Status: expected %s, got %s", i, tc.expected[i].Status, container.Status)
				}
				if container.State != tc.expected[i].State {
					t.Errorf("container[%d].State: expected %s, got %s", i, tc.expected[i].State, container.State)
				}
			}
		})
	}
}

func TestParseNetworkOutput(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []Network
	}{
		{
			name:     "empty output",
			input:    "",
			expected: []Network{},
		},
		{
			name:  "single network",
			input: `{"ID":"abc123","Name":"myproject-1-network"}`,
			expected: []Network{
				{ID: "abc123", Name: "myproject-1-network"},
			},
		},
		{
			name: "multiple networks",
			input: `{"ID":"abc123","Name":"bridge"}
{"ID":"def456","Name":"myproject-1-network"}
{"ID":"ghi789","Name":"myproject-2-network"}`,
			expected: []Network{
				{ID: "abc123", Name: "bridge"},
				{ID: "def456", Name: "myproject-1-network"},
				{ID: "ghi789", Name: "myproject-2-network"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseNetworkOutput(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(result) != len(tc.expected) {
				t.Fatalf("expected %d networks, got %d", len(tc.expected), len(result))
			}

			for i, network := range result {
				if network.ID != tc.expected[i].ID {
					t.Errorf("network[%d].ID: expected %s, got %s", i, tc.expected[i].ID, network.ID)
				}
				if network.Name != tc.expected[i].Name {
					t.Errorf("network[%d].Name: expected %s, got %s", i, tc.expected[i].Name, network.Name)
				}
			}
		})
	}
}

func TestParseVolumeOutput(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []Volume
	}{
		{
			name:     "empty output",
			input:    "",
			expected: []Volume{},
		},
		{
			name:  "single volume",
			input: `{"Name":"myproject-1-postgres-data","Mountpoint":"/var/lib/docker/volumes/myproject-1-postgres-data/_data"}`,
			expected: []Volume{
				{Name: "myproject-1-postgres-data", Mountpoint: "/var/lib/docker/volumes/myproject-1-postgres-data/_data"},
			},
		},
		{
			name: "multiple volumes",
			input: `{"Name":"myproject-1-postgres-data","Mountpoint":"/var/lib/docker/volumes/myproject-1-postgres-data/_data"}
{"Name":"myproject-1-redis-data","Mountpoint":"/var/lib/docker/volumes/myproject-1-redis-data/_data"}`,
			expected: []Volume{
				{Name: "myproject-1-postgres-data", Mountpoint: "/var/lib/docker/volumes/myproject-1-postgres-data/_data"},
				{Name: "myproject-1-redis-data", Mountpoint: "/var/lib/docker/volumes/myproject-1-redis-data/_data"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseVolumeOutput(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(result) != len(tc.expected) {
				t.Fatalf("expected %d volumes, got %d", len(tc.expected), len(result))
			}

			for i, volume := range result {
				if volume.Name != tc.expected[i].Name {
					t.Errorf("volume[%d].Name: expected %s, got %s", i, tc.expected[i].Name, volume.Name)
				}
				if volume.Mountpoint != tc.expected[i].Mountpoint {
					t.Errorf("volume[%d].Mountpoint: expected %s, got %s", i, tc.expected[i].Mountpoint, volume.Mountpoint)
				}
			}
		})
	}
}

func TestContainerFilter_NamePattern(t *testing.T) {
	// This test verifies the filter logic in ListContainers
	// We test the pattern matching logic directly

	containers := []Container{
		{ID: "1", Name: "myproject-1-web"},
		{ID: "2", Name: "myproject-1-db"},
		{ID: "3", Name: "myproject-2-web"},
		{ID: "4", Name: "otherproject-1-web"},
	}

	testCases := []struct {
		pattern  string
		expected int
	}{
		{pattern: "myproject-1", expected: 2},
		{pattern: "myproject-\\d+-web", expected: 2},
		{pattern: "myproject", expected: 3},
		{pattern: "nonexistent", expected: 0},
	}

	for _, tc := range testCases {
		t.Run(tc.pattern, func(t *testing.T) {
			// Simulate the filtering logic from ListContainers
			var filtered []Container
			re, err := compilePattern(tc.pattern)
			if err != nil {
				t.Fatalf("failed to compile pattern: %v", err)
			}

			for _, c := range containers {
				if re.MatchString(c.Name) {
					filtered = append(filtered, c)
				}
			}

			if len(filtered) != tc.expected {
				t.Errorf("pattern %q: expected %d matches, got %d", tc.pattern, tc.expected, len(filtered))
			}
		})
	}
}

// compilePattern is a helper to test pattern matching
func compilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(pattern)
}
