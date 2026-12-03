package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
)

func explicitNativeCLIPath(provider string) string {
	override := "AGENTFLOW_" + strings.ToUpper(strings.ReplaceAll(provider, "-", "_")) + "_BIN"
	if provider == "claude-code" {
		override = "AGENTFLOW_CLAUDE_BIN"
	}
	if binary := strings.TrimSpace(os.Getenv(override)); binary != "" && fileIsExecutable(binary) {
		return binary
	}
	return ""
}

// Pin host executables for platform-owned workflow runs. Docker sandboxes and
// connected runners resolve the CLI on their own execution machines.
func pinNativeExecutorCLI(ctx context.Context, driver, runID string, executor domain.ExecutorDefinition) (string, *managedcli.ClaimLease, error) {
	switch driver {
	case "local", "seatbelt", "bwrap":
	default:
		return "", nil, nil
	}
	root := strings.TrimSpace(os.Getenv("AGENTFLOW_MANAGED_CLI_ROOT"))
	kind := strings.TrimSpace(executor.Kind)
	if root == "" || !managedcli.Supports(kind) {
		return "", nil, nil
	}
	if binary := strings.TrimSpace(executor.Binary); binary != "" && binary != conversationBinary(kind) {
		return "", nil, nil
	}
	if path := explicitNativeCLIPath(kind); path != "" {
		return path, nil, nil
	}
	lease, err := managedcli.BeginClaim(ctx, root)
	if err != nil {
		return "", nil, fmt.Errorf("managed CLI usage for %s: %w", kind, err)
	}
	var inventory managedcli.Inventory
	if runID = strings.TrimSpace(runID); runID != "" {
		inventory, err = managedcli.PinInventory(root, "platform:"+runID)
	} else {
		inventory, err = managedcli.ReadInventory(root)
	}
	if err != nil {
		lease.Close()
		return "", nil, fmt.Errorf("managed CLI inventory for %s: %w", kind, err)
	}
	if binary, ok := inventory.BinaryFor(kind); ok {
		return binary, lease, nil
	}
	// Keep the legacy host path when the host still provides the binary: a
	// run pinned before a managed activation must not switch sources
	// mid-run, exactly like a runner stays on its own installation.
	if _, err := exec.LookPath(conversationBinary(kind)); err == nil {
		return "", nil, lease.Close()
	}
	// The pin predates this provider's installation and the host has no
	// legacy binary either: resolve the provider from the current inventory
	// while the pin keeps the versions it already has, so the run does not
	// fail forever once the CLI is installed.
	if current, readErr := managedcli.ReadInventory(root); readErr == nil {
		if binary, ok := current.BinaryFor(kind); ok {
			return binary, lease, nil
		}
	}
	return "", nil, lease.Close()
}

// bwrap overlays a private /tmp. Restore only the selected installation, as a
// read-only bind, when the managed executable lives beneath that directory.
func withBwrapManagedCLI(command CommandSpec, driver string) CommandSpec {
	if driver != "bwrap" || !managedcli.Supports(command.Provider) || len(command.Argv) == 0 || !filepath.IsAbs(command.Argv[0]) {
		return command
	}
	root := strings.TrimSpace(os.Getenv("AGENTFLOW_MANAGED_CLI_ROOT"))
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || root == "/" {
		return command
	}
	base := filepath.Join(root, "providers", command.Provider)
	relative, err := filepath.Rel(base, command.Argv[0])
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return command
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return command
	}
	releaseDir, _, _ := strings.Cut(relative, string(filepath.Separator))
	providerDir := filepath.Join(resolvedRoot, "providers", command.Provider)
	install := filepath.Join(providerDir, releaseDir)
	binary, err := filepath.EvalSymlinks(command.Argv[0])
	if err != nil {
		return command
	}
	resolvedRelative, err := filepath.Rel(install, binary)
	if err != nil || !filepath.IsLocal(resolvedRelative) {
		return command
	}
	// A symlinked ancestor in /tmp can be hidden even when its target is
	// visible. Resolve the root prefix without changing an npm bin symlink.
	if path := filepath.Join(providerDir, relative); path != command.Argv[0] {
		command.Argv = slices.Clone(command.Argv)
		command.Argv[0] = path
	}
	privateTmp, err := filepath.EvalSymlinks("/tmp")
	if err == nil && strings.HasPrefix(install, privateTmp+string(filepath.Separator)) {
		command.managedCLIInstall = install
	}
	return command
}
