package reims

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// NeedsEACS reports whether an ARM64 VM directory still holds the pre-EACS
// backup files written by `reims-restore` (`isc.pre-eacs` and `aux.pre-eacs`).
// On first boot macOS runs EACS (`mobile_obliterator`) to create the encrypted
// Data volume and resets the VM; `reims-restore finish-eacs <vmDir>` then
// restores LocalPolicy nonces and removes these files so Setup Assistant boots.
func NeedsEACS(vmDir string) bool {
	if strings.TrimSpace(vmDir) == "" {
		return false
	}
	stISC, errISC := os.Stat(filepath.Join(vmDir, "isc.pre-eacs"))
	stAux, errAux := os.Stat(filepath.Join(vmDir, "aux.pre-eacs"))
	return errISC == nil && !stISC.IsDir() && errAux == nil && !stAux.IsDir()
}

// FinishEACS runs `reims-restore finish-eacs <vmDir>` using the active runtime's
// bundled `reims-restore` binary and isolated environment. Upstream `finish-eacs`
// checks `aux.img.trimmed` read-only first and refuses to touch `.pre-eacs` if
// first-boot EACS has not completed yet.
func (c *Client) FinishEACS(ctx context.Context, restoreBinary, vmDir string, stdout, stderr io.Writer) error {
	if strings.TrimSpace(restoreBinary) == "" {
		return fmt.Errorf("reims-restore binary path is empty")
	}
	if _, err := os.Stat(restoreBinary); err != nil {
		return fmt.Errorf("reims-restore not found in runtime (%s): %w", restoreBinary, err)
	}
	if strings.TrimSpace(vmDir) == "" {
		return fmt.Errorf("VM directory is required for finish-eacs")
	}
	cmd := exec.CommandContext(ctx, restoreBinary, "finish-eacs", vmDir)
	configureCmd(cmd)
	cmd.Env = c.Env
	if stdout != nil {
		cmd.Stdout = stdout
	}
	if stderr != nil {
		cmd.Stderr = stderr
	}
	return cmd.Run()
}
