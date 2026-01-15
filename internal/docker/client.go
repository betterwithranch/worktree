package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	werrors "github.com/craigisrael/worktree-cli/internal/errors"
)

// DockerClient implements the Client interface using docker CLI
type DockerClient struct {
	// dockerPath is the path to the docker executable
	dockerPath string
}

// NewClient creates a new Docker client
func NewClient() *DockerClient {
	return &DockerClient{
		dockerPath: "docker",
	}
}

// IsAvailable checks if Docker is available and running
func (c *DockerClient) IsAvailable(ctx context.Context) bool {
	cmd := exec.CommandContext(ctx, c.dockerPath, "info")
	return cmd.Run() == nil
}

// ListContainers returns containers matching the filter
func (c *DockerClient) ListContainers(ctx context.Context, filter ContainerFilter) ([]Container, error) {
	args := []string{"ps", "--format", "{{json .}}"}
	if filter.All {
		args = append(args, "-a")
	}

	// Add label filters
	for key, value := range filter.Labels {
		args = append(args, "--filter", fmt.Sprintf("label=%s=%s", key, value))
	}

	output, err := c.runCommand(ctx, args...)
	if err != nil {
		return nil, werrors.NewDockerError("list containers", err)
	}

	containers, err := parseContainerOutput(output)
	if err != nil {
		return nil, err
	}

	// Filter by name pattern if provided
	if filter.NamePattern != "" {
		re, err := regexp.Compile(filter.NamePattern)
		if err != nil {
			return nil, fmt.Errorf("invalid name pattern: %w", err)
		}

		var filtered []Container
		for _, c := range containers {
			if re.MatchString(c.Name) {
				filtered = append(filtered, c)
			}
		}
		return filtered, nil
	}

	return containers, nil
}

// StopContainer stops a container
func (c *DockerClient) StopContainer(ctx context.Context, containerID string, timeout int) error {
	args := []string{"stop"}
	if timeout > 0 {
		args = append(args, "-t", fmt.Sprintf("%d", timeout))
	}
	args = append(args, containerID)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("stop container", err)
	}
	return nil
}

// RemoveContainer removes a container
func (c *DockerClient) RemoveContainer(ctx context.Context, containerID string, force bool) error {
	args := []string{"rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, containerID)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("remove container", err)
	}
	return nil
}

// RemoveContainersBatch removes multiple containers in a single command
func (c *DockerClient) RemoveContainersBatch(ctx context.Context, containerIDs []string, force bool) error {
	if len(containerIDs) == 0 {
		return nil
	}

	args := []string{"rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, containerIDs...)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("remove containers batch", err)
	}
	return nil
}

// StopContainersBatch stops multiple containers in a single command
func (c *DockerClient) StopContainersBatch(ctx context.Context, containerIDs []string, timeout int) error {
	if len(containerIDs) == 0 {
		return nil
	}

	args := []string{"stop"}
	if timeout > 0 {
		args = append(args, "-t", fmt.Sprintf("%d", timeout))
	}
	args = append(args, containerIDs...)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("stop containers batch", err)
	}
	return nil
}

// StopAndRemoveContainer stops and removes a container
func (c *DockerClient) StopAndRemoveContainer(ctx context.Context, containerID string) error {
	// First try to stop
	if err := c.StopContainer(ctx, containerID, 10); err != nil {
		// If stop fails, force remove
		return c.RemoveContainer(ctx, containerID, true)
	}
	return c.RemoveContainer(ctx, containerID, false)
}

// ListNetworks returns networks matching the filter
func (c *DockerClient) ListNetworks(ctx context.Context, filter NetworkFilter) ([]Network, error) {
	args := []string{"network", "ls", "--format", "{{json .}}"}

	output, err := c.runCommand(ctx, args...)
	if err != nil {
		return nil, werrors.NewDockerError("list networks", err)
	}

	networks, err := parseNetworkOutput(output)
	if err != nil {
		return nil, err
	}

	// Filter by name pattern if provided
	if filter.NamePattern != "" {
		re, err := regexp.Compile(filter.NamePattern)
		if err != nil {
			return nil, fmt.Errorf("invalid name pattern: %w", err)
		}

		var filtered []Network
		for _, n := range networks {
			if re.MatchString(n.Name) {
				filtered = append(filtered, n)
			}
		}
		return filtered, nil
	}

	return networks, nil
}

// RemoveNetwork removes a network
func (c *DockerClient) RemoveNetwork(ctx context.Context, networkID string) error {
	_, err := c.runCommand(ctx, "network", "rm", networkID)
	if err != nil {
		return werrors.NewDockerError("remove network", err)
	}
	return nil
}

// RemoveNetworksBatch removes multiple networks in a single command
func (c *DockerClient) RemoveNetworksBatch(ctx context.Context, networkIDs []string) error {
	if len(networkIDs) == 0 {
		return nil
	}

	args := []string{"network", "rm"}
	args = append(args, networkIDs...)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("remove networks batch", err)
	}
	return nil
}

// ListVolumes returns volumes matching the filter
func (c *DockerClient) ListVolumes(ctx context.Context, filter VolumeFilter) ([]Volume, error) {
	args := []string{"volume", "ls", "--format", "{{json .}}"}

	output, err := c.runCommand(ctx, args...)
	if err != nil {
		return nil, werrors.NewDockerError("list volumes", err)
	}

	volumes, err := parseVolumeOutput(output)
	if err != nil {
		return nil, err
	}

	// Filter by name pattern if provided
	if filter.NamePattern != "" {
		re, err := regexp.Compile(filter.NamePattern)
		if err != nil {
			return nil, fmt.Errorf("invalid name pattern: %w", err)
		}

		var filtered []Volume
		for _, v := range volumes {
			if re.MatchString(v.Name) {
				filtered = append(filtered, v)
			}
		}
		return filtered, nil
	}

	return volumes, nil
}

// RemoveVolume removes a volume
func (c *DockerClient) RemoveVolume(ctx context.Context, volumeName string, force bool) error {
	args := []string{"volume", "rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, volumeName)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("remove volume", err)
	}
	return nil
}

// RemoveVolumesBatch removes multiple volumes in a single command
func (c *DockerClient) RemoveVolumesBatch(ctx context.Context, volumeNames []string, force bool) error {
	if len(volumeNames) == 0 {
		return nil
	}

	args := []string{"volume", "rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, volumeNames...)

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("remove volumes batch", err)
	}
	return nil
}

// ComposeDown stops and removes containers for a compose project
func (c *DockerClient) ComposeDown(ctx context.Context, projectName string, removeVolumes bool) error {
	args := []string{"compose", "-p", projectName, "down"}
	if removeVolumes {
		args = append(args, "-v")
	}

	_, err := c.runCommand(ctx, args...)
	if err != nil {
		return werrors.NewDockerError("compose down", err)
	}
	return nil
}

// IsComposeRunning checks if a compose project has running containers
func (c *DockerClient) IsComposeRunning(ctx context.Context, projectName string) (bool, error) {
	containers, err := c.ListContainers(ctx, ContainerFilter{
		Labels: map[string]string{
			"com.docker.compose.project": projectName,
		},
	})
	if err != nil {
		return false, err
	}
	return len(containers) > 0, nil
}

// runCommand executes a docker command and returns the output
func (c *DockerClient) runCommand(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.dockerPath, args...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		// Include stderr in the error message
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return "", fmt.Errorf("%w: %s", err, errMsg)
		}
		return "", err
	}

	return stdout.String(), nil
}

// Container JSON structure from docker ps
type containerJSON struct {
	ID     string `json:"ID"`
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	Status string `json:"Status"`
	State  string `json:"State"`
}

func parseContainerOutput(output string) ([]Container, error) {
	var containers []Container

	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		var cj containerJSON
		if err := json.Unmarshal([]byte(line), &cj); err != nil {
			// Skip malformed lines
			continue
		}

		containers = append(containers, Container{
			ID:     cj.ID,
			Name:   cj.Names,
			Image:  cj.Image,
			Status: cj.Status,
			State:  cj.State,
		})
	}

	return containers, nil
}

// Network JSON structure from docker network ls
type networkJSON struct {
	ID   string `json:"ID"`
	Name string `json:"Name"`
}

func parseNetworkOutput(output string) ([]Network, error) {
	var networks []Network

	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		var nj networkJSON
		if err := json.Unmarshal([]byte(line), &nj); err != nil {
			continue
		}

		networks = append(networks, Network{
			ID:   nj.ID,
			Name: nj.Name,
		})
	}

	return networks, nil
}

// Volume JSON structure from docker volume ls
type volumeJSON struct {
	Name       string `json:"Name"`
	Mountpoint string `json:"Mountpoint"`
}

func parseVolumeOutput(output string) ([]Volume, error) {
	var volumes []Volume

	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		var vj volumeJSON
		if err := json.Unmarshal([]byte(line), &vj); err != nil {
			continue
		}

		volumes = append(volumes, Volume{
			Name:       vj.Name,
			Mountpoint: vj.Mountpoint,
		})
	}

	return volumes, nil
}
