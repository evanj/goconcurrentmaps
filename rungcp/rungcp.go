package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	expectedModulePath = "github.com/evanj/goconcurrentmaps"
	instanceNamePrefix = "evanjones-deleteme-bench-"
	region             = "us-central1"
	defaultZone        = region + "-b"
)

type moduleInfo struct {
	Path string
	Dir  string
}

// runGcloudCommand logs and executes a gcloud command, returning the combined output and error.
func runGcloudCommand(args ...string) ([]byte, error) {
	slog.Info("Executing gcloud", "command", fmt.Sprintf("gcloud %s", strings.Join(args, " ")))
	cmd := exec.Command("gcloud", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		slog.Info("gcloud failed TODO", "output", string(output), "error", err.Error())
	}
	return output, err
}

type instanceConfig struct {
	goarch      string
	machineType string
	image       string
	outputFile  string
}

func (i instanceConfig) instanceName() string {
	return instanceNamePrefix + i.goarch
}

var instances = []instanceConfig{
	{
		goarch:      "arm64",
		machineType: "c4a-highcpu-8",
		image:       "debian-12",
		outputFile:  "arm64_google_axion_c4a.txt",
	},
	{
		goarch:      "amd64",
		machineType: "c4d-highcpu-16",
		image:       "debian-12",
		outputFile:  "amd64_amd_zen5_c4d.txt",
	},
}

func main() {
	if err := run(); err != nil {
		slog.Error("Fatal error", "error", err)
		os.Exit(1)
	}
	slog.Info("Successfully completed all operations")
}

func getGoModuleInfo() (string, error) {
	slog.Info("Getting module information...")

	cmd := exec.Command("go", "list", "-m", "-json")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to run 'go list -m -json': %w\nOutput: %s", err, string(output))
	}

	var modInfo moduleInfo
	if err := json.Unmarshal(output, &modInfo); err != nil {
		return "", fmt.Errorf("failed to parse module info: %w", err)
	}

	if modInfo.Path != expectedModulePath {
		return "", fmt.Errorf("module path is %q, expected %q", modInfo.Path, expectedModulePath)
	}

	slog.Info("Module detected", "path", modInfo.Path, "root", modInfo.Dir)

	return modInfo.Dir, nil
}

func run() error {
	// Step 0: Get and validate module info
	moduleRoot, err := getGoModuleInfo()
	if err != nil {
		return err
	}

	// Step 1: Build test binaries for each architecture
	slog.Info("Step 1: Building test binaries...")
	for _, inst := range instances {
		if err := buildTestBinary(moduleRoot, inst); err != nil {
			return fmt.Errorf("failed to build binary for %s: %w", inst.goarch, err)
		}
	}

	// Step 2: Create compute instances
	slog.Info("Step 2: Creating compute instances if needed...")
	instanceZones := map[string]string{}
	for _, inst := range instances {
		instanceName := inst.instanceName()
		slog.Info("Finding instance", "instance", instanceName)
		instanceZone, err := getInstanceZone(instanceName)
		if err != nil {
			return fmt.Errorf("failed to get zone for instance %s: %w", instanceName, err)
		}

		if instanceZone == "" {
			instanceZone = defaultZone
			if err := createInstance(defaultZone, inst); err != nil {
				return fmt.Errorf("failed to create instance for %s: %w", inst.goarch, err)
			}
		}

		instanceZones[inst.goarch] = instanceZone
	}

	// Step 4: Wait for instances to be running
	slog.Info("Step 4: Waiting for instances to be running...")
	for _, inst := range instances {
		if err := waitForInstance(instanceZones[inst.goarch], inst); err != nil {
			return fmt.Errorf("failed waiting for instance %s: %w", inst.goarch, err)
		}
	}

	// Step 5: Copy executables to instances
	slog.Info("Step 5: Copying executables to instances...")
	for _, inst := range instances {
		if err := copyExecutable(moduleRoot, instanceZones[inst.goarch], inst); err != nil {
			return fmt.Errorf("failed to copy executable to %s: %w", inst.goarch, err)
		}
	}

	// Step 6: Run benchmarks and collect output
	slog.Info("Step 6: Running benchmarks and collecting output...")
	for _, inst := range instances {
		if err := runBenchmark(moduleRoot, instanceZones[inst.goarch], inst); err != nil {
			return fmt.Errorf("failed to run benchmark on %s: %w", inst.goarch, err)
		}
	}

	// Step 7: Delete compute instances
	slog.Info("Step 7: Deleting compute instances...")
	for _, inst := range instances {
		if err := deleteInstance(instanceZones[inst.goarch], inst); err != nil {
			return fmt.Errorf("failed to delete instance for %s: %w", inst.goarch, err)
		}
	}

	return nil
}

func getInstanceZone(instanceName string) (string, error) {
	return listZoneViaAPI(instanceName)
}

func buildTestBinary(moduleRoot string, inst instanceConfig) error {
	binaryName := fmt.Sprintf("goconcurrent-bench-%s.exe", inst.goarch)
	slog.Info("Building test binary", "binary", binaryName, "goarch", inst.goarch)

	cmd := exec.Command("go", "test", "-c", "-o", binaryName)
	cmd.Dir = moduleRoot
	cmd.Env = append(os.Environ(),
		"GOOS=linux",
		fmt.Sprintf("GOARCH=%s", inst.goarch),
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build failed: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Successfully built binary", "binary", binaryName)
	return nil
}

func createInstance(instanceZone string, inst instanceConfig) error {
	instanceName := inst.instanceName()
	slog.Info("Creating new instance", "instance", instanceName, "machine_type", inst.machineType, "zone", instanceZone)

	// Get the latest Debian 12 image
	const imageProject = "debian-cloud"
	imageFamily := "debian-12"
	if inst.goarch == "arm64" {
		imageFamily = "debian-12-arm64"
	}

	args := []string{
		"compute", "instances", "create", instanceName,
		"--zone=" + instanceZone,
		"--machine-type=" + inst.machineType,
		"--image-family=" + imageFamily,
		"--image-project=" + imageProject,
		"--provisioning-model=SPOT",
		"--instance-termination-action=DELETE",
		"--boot-disk-size=10GB",
		"--boot-disk-type=hyperdisk-balanced",
		"--metadata=enable-oslogin=true",
		"--network-interface=network-tier=STANDARD,nic-type=GVNIC,stack-type=IPV4_ONLY,subnet=default",
	}

	output, err := runGcloudCommand(args...)
	if err != nil {
		// Check if instance already exists
		if strings.Contains(string(output), "already exists") {
			slog.Info("Instance already exists, skipping creation", "instance", instanceName)
			return nil
		}
		return fmt.Errorf("create instance failed: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Successfully created instance", "instance", instanceName)
	return nil
}

func waitForInstance(instanceZone string, inst instanceConfig) error {
	instanceName := inst.instanceName()
	slog.Info("Waiting for instance to be running", "instance", instanceName, "zone", instanceZone)

	maxAttempts := 60
	for i := 0; i < maxAttempts; i++ {
		output, err := runGcloudCommand("compute", "instances", "describe",
			instanceName, "--zone="+instanceZone, "--format=get(status)")
		if err != nil {
			return fmt.Errorf("failed to check instance status: %w\nOutput: %s", err, string(output))
		}

		status := strings.TrimSpace(string(output))
		slog.Debug("Checking instance status", "instance", instanceName, "status", status)

		if status == "RUNNING" {
			// Wait an additional few seconds for SSH to be ready
			slog.Info("Instance is running, waiting for SSH", "instance", instanceName)
			time.Sleep(10 * time.Second)
			return nil
		}

		if status == "TERMINATED" || status == "STOPPING" || status == "STOPPED" {
			return fmt.Errorf("instance %s failed with status: %s", instanceName, status)
		}

		time.Sleep(5 * time.Second)
	}

	return fmt.Errorf("timeout waiting for instance %s", instanceName)
}

func copyExecutable(moduleRoot string, instanceZone string, inst instanceConfig) error {
	instanceName := inst.instanceName()
	binaryName := fmt.Sprintf("goconcurrent-bench-%s.exe", inst.goarch)
	sourcePath := filepath.Join(moduleRoot, binaryName)

	slog.Info("Copying executable to instance", "binary", binaryName, "instance", instanceName, "zone", instanceZone)

	output, err := runGcloudCommand("compute", "scp",
		sourcePath,
		instanceName+":/tmp/"+binaryName,
		"--zone="+instanceZone,
		"--tunnel-through-iap")
	if err != nil {
		return fmt.Errorf("scp failed: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Successfully copied executable", "instance", instanceName)

	// Remove the local binary file after successful upload
	if err := os.Remove(sourcePath); err != nil {
		slog.Warn("Failed to remove local binary", "binary", binaryName, "error", err)
	} else {
		slog.Info("Removed local binary", "binary", binaryName)
	}

	return nil
}

func runBenchmark(moduleRoot string, instanceZone string, inst instanceConfig) error {
	instanceName := inst.instanceName()
	binaryName := fmt.Sprintf("goconcurrent-bench-%s.exe", inst.goarch)
	remotePath := "/tmp/" + binaryName

	slog.Info("Running benchmark on instance", "instance", instanceName, "zone", instanceZone)

	// Make the binary executable and run it
	remoteCmd := fmt.Sprintf("chmod +x %s && %s -test.bench=. -test.benchtime=1s -test.benchmem", remotePath, remotePath)

	output, err := runGcloudCommand("compute", "ssh",
		instanceName,
		"--zone="+instanceZone,
		"--tunnel-through-iap",
		"--command="+remoteCmd)
	if err != nil {
		return fmt.Errorf("benchmark execution failed: %w\nOutput: %s", err, string(output))
	}

	// Write output to file
	outputPath := filepath.Join(moduleRoot, inst.outputFile)
	if err := os.WriteFile(outputPath, output, 0644); err != nil {
		return fmt.Errorf("failed to write output file: %w", err)
	}

	slog.Info("Successfully completed benchmark", "instance", instanceName, "output", inst.outputFile)
	return nil
}

func deleteInstance(instanceZone string, inst instanceConfig) error {
	instanceName := inst.instanceName()
	slog.Info("Deleting instance", "instance", instanceName, "zone", instanceZone)

	output, err := runGcloudCommand("compute", "instances", "delete",
		instanceName,
		"--zone="+instanceZone,
		"--quiet")
	if err != nil {
		return fmt.Errorf("delete instance failed: %w\nOutput: %s", err, string(output))
	}

	slog.Info("Successfully deleted instance", "instance", instanceName)
	return nil
}

func getGCPProject() (string, error) {
	cmd := exec.Command("gcloud", "config", "get-value", "project")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get project: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func getAccessToken() (string, error) {
	cmd := exec.Command("gcloud", "auth", "print-access-token")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get access token: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

type instanceAggregatedList struct {
	Items map[string]struct {
		Instances []struct {
			Name string `json:"name"`
			Zone string `json:"zone"`
		} `json:"instances"`
	} `json:"items"`
}

// listZoneViaAPI lists the zone for an instance via the Compute Engine API. This does not
// appear to be accessible via the gcloud CLI.
func listZoneViaAPI(instanceName string) (string, error) {
	slog.Info("Getting zone for instance via API ...", "instance", instanceName)

	// Get project ID
	project, err := getGCPProject()
	if err != nil {
		return "", err
	}

	// Get access token
	token, err := getAccessToken()
	if err != nil {
		return "", err
	}

	// Build URL with filter
	// Filter format: name eq ^instance-name$
	filterValue := fmt.Sprintf("name eq ^%s$", instanceName)
	apiURL := fmt.Sprintf("https://compute.googleapis.com/compute/v1/projects/%s/aggregated/instances?alt=json&filter=%s&maxResults=500",
		project, url.QueryEscape(filterValue))

	slog.Info("Making API request", "url", apiURL)

	// Create request
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Add authorization header
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	// Make request
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var result instanceAggregatedList
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	// Find the instance in the results
	for zonePath, zoneData := range result.Items {
		for _, instance := range zoneData.Instances {
			if instance.Name == instanceName {
				// Extract zone name from the full zone URL
				// Format: https://www.googleapis.com/compute/v1/projects/PROJECT/zones/us-central1-c
				parts := strings.Split(instance.Zone, "/")
				if len(parts) > 0 {
					zone := parts[len(parts)-1]
					slog.Info("Found instance via API", "instance", instanceName, "zone", zone)
					return zone, nil
				}
				// Fallback: extract from zonePath
				// Format: zones/us-central1-c
				if strings.HasPrefix(zonePath, "zones/") {
					zone := strings.TrimPrefix(zonePath, "zones/")
					slog.Info("Found instance via API (from path)", "instance", instanceName, "zone", zone)
					return zone, nil
				}
			}
		}
	}

	// Instance not found
	return "", nil
}
