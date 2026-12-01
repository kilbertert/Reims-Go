package app

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/qmp"
	"github.com/Nwflower/reims-go/internal/vmstart"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// tryAutoFinishEACSBeforeStart checks whether an ARM64 VM still has .pre-eacs
// markers from a previous boot that already finished EACS (e.g. user stopped
// QEMU manually after EACS reset). Upstream `reims-restore finish-eacs` reads
// `aux.img.trimmed` read-only first and refuses to touch `.pre-eacs` if EACS
// has not yet completed, so this pre-start probe is safe and idempotent.
func (a *App) tryAutoFinishEACSBeforeStart(ctx context.Context, prep *vmstart.Prep, name string, cur *reims.VMDetail) {
	if cur == nil || !cur.IsArm64() || !cur.NeedsEACS || cur.Directory == "" {
		return
	}
	if !prep.Runtime.HasArm64() {
		return
	}
	if err := prep.Client.FinishEACS(ctx, prep.Runtime.ReimsRestorePath(), cur.Directory, io.Discard, io.Discard); err == nil {
		cur.NeedsEACS = reims.NeedsEACS(cur.Directory)
		a.emitLog(name, "Completed pending ARM64 first-boot EACS finalization (finish-eacs); booting into macOS Setup Assistant...")
	}
}

// watchEACSFirstBoot monitors an ARM64 VM's initial EACS boot over its private
// QMP socket. Once macOS completes EACS (`mobile_obliterator`) and requests a
// guest-reset, QEMU exits cleanly under `-no-reboot`, Reims-Go runs
// `reims-restore finish-eacs <vmDir>`, and automatically starts the VM into
// macOS Setup Assistant.
func (a *App) watchEACSFirstBoot(name, qmpAddr string) {
	a.cancelRebootWatcher(name)
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	watchCtx, cancel := context.WithCancel(baseCtx)
	a.mu.Lock()
	a.nextWatcherID++
	myID := a.nextWatcherID
	a.rebootWatchers[name] = rebootWatcherEntry{id: myID, cancel: cancel}
	a.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			if cur, ok := a.rebootWatchers[name]; ok && cur.id == myID {
				delete(a.rebootWatchers, name)
			}
			a.mu.Unlock()
		}()

		reason, err := qmp.WatchShutdownReason(watchCtx, qmpAddr)
		if err != nil {
			if watchCtx.Err() == nil {
				a.emitLog(name, "ARM64 EACS first-boot monitor disconnected: "+err.Error())
			}
			return
		}
		if reason != "guest-reset" {
			if reason != "" {
				a.emitLog(name, "ARM64 EACS first-boot: VM exited ("+reason+"), waiting for manual restart")
			}
			return
		}
		a.mu.Lock()
		tr := a.transitions[name]
		a.mu.Unlock()
		if tr == "stopping" {
			return
		}

		a.emitLog(name, "ARM64 first-boot EACS storage initialization completed (guest-reset); finalizing LocalPolicy via reims-restore finish-eacs...")
		oldPID := a.cachedVMPID(name)
		prep, err := a.prep(name)
		if err != nil {
			a.emitLog(name, "ARM64 EACS finalization aborted: "+err.Error())
			return
		}
		c := prep.Client

		deadline := time.Now().Add(vmExitWaitTimeout)
		waitedPID := 0
		if oldPID > 0 {
			a.waitForVMProcessExit(watchCtx, oldPID, time.Until(deadline))
			waitedPID = oldPID
		}
		for time.Now().Before(deadline) {
			if watchCtx.Err() != nil {
				return
			}
			vms, err := c.List(watchCtx)
			if err == nil {
				stopped := false
				for _, vm := range vms {
					if vm.Name != name {
						continue
					}
					if vm.PID != nil && *vm.PID > 0 && oldPID == 0 {
						oldPID = *vm.PID
					}
					if vm.State == "stopped" {
						stopped = true
					}
					break
				}
				if stopped {
					break
				}
				if oldPID > 0 && oldPID != waitedPID {
					a.waitForVMProcessExit(watchCtx, oldPID, time.Until(deadline))
					waitedPID = oldPID
					continue
				}
			}
			select {
			case <-watchCtx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
		if oldPID > 0 && oldPID != waitedPID {
			a.waitForVMProcessExit(watchCtx, oldPID, time.Until(deadline))
		}
		if watchCtx.Err() != nil {
			return
		}

		det, serr := c.Show(watchCtx, name)
		if serr != nil || det.Directory == "" {
			a.emitLog(name, fmt.Sprintf("ARM64 EACS finalization aborted: could not locate VM directory (%v)", serr))
			return
		}
		w := vmstart.LineWriter(func(line string) { a.emitLog(name, line) })
		if ferr := c.FinishEACS(watchCtx, prep.Runtime.ReimsRestorePath(), det.Directory, w, w); ferr != nil {
			a.emitLog(name, "ARM64 EACS finish-eacs failed: "+ferr.Error())
			return
		}
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
		}

		a.waitForCommitMemoryReclaim(watchCtx, c, name, "ARM64 EACS restart")
		if watchCtx.Err() != nil {
			return
		}
		a.emitLog(name, "ARM64 EACS complete; starting VM into macOS Setup Assistant...")
		if err := a.StartVM(name); err != nil {
			a.emitLog(name, "ARM64 post-EACS start failed: "+err.Error())
		}
	}()
}

// FinishEACS is a Wails binding that manually runs `reims-restore finish-eacs`
// on a stopped ARM64 VM (fallback if the user stopped the VM manually after
// first-boot EACS reset or ran headless).
func (a *App) FinishEACS(name string) error {
	prep, err := a.prep(name)
	if err != nil {
		return err
	}
	if err := prep.CheckRuntimeForVM(true); err != nil {
		return err
	}
	c := prep.Client
	ctx := a.baseCtx()
	d, err := c.Show(ctx, name)
	if err != nil {
		return err
	}
	if !d.IsArm64() {
		return fmt.Errorf("%s is not an ARM64 VM", name)
	}
	if a.isVMRunning(ctx, c, name, d) {
		return fmt.Errorf("stop %s before running finish-eacs", name)
	}
	if !reims.NeedsEACS(d.Directory) {
		return nil
	}
	w := vmstart.LineWriter(func(line string) { a.emitLog(name, line) })
	a.emitLog(name, "Running reims-restore finish-eacs for "+name+"...")
	if err := c.FinishEACS(ctx, prep.Runtime.ReimsRestorePath(), d.Directory, w, w); err != nil {
		a.emitLog(name, "finish-eacs error: "+err.Error())
		return err
	}
	a.emitLog(name, "EACS finalized; next start will enter macOS Setup Assistant.")
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}
