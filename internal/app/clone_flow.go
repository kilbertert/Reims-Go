package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	"github.com/Nwflower/reims-go/internal/vmstart"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// CloneVMCoW derives a new VM instantaneously from a stopped source VM using a
// qcow2 copy-on-write overlay (`qemu-img create -f qcow2 -b <src> -F qcow2`)
// so the source golden disk is never mutated while the clone gets its own fresh
// OpenCore identity (SMBIOS/serial/MAC) via `reims-ctl create --disk --disk-mode in-place`.
func (a *App) CloneVMCoW(sourceName, cloneName string) error {
	cloneName = strings.TrimSpace(cloneName)
	if cloneName == "" {
		return fmt.Errorf("clone VM name is required")
	}
	if strings.EqualFold(sourceName, cloneName) {
		return fmt.Errorf("clone name must differ from source VM")
	}

	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil {
		return err
	}
	c := reims.NewClient(&cfgCopy, *active)
	ctx := a.baseCtx()

	src, err := a.GetVMDetail(sourceName)
	if err != nil {
		return err
	}
	if src.IsArm64() {
		return fmt.Errorf("CoW cloning is currently supported on x86-64 qcow2 VMs only")
	}
	if a.isVMRunning(ctx, c, sourceName, src) {
		return fmt.Errorf("stop %s before deriving a CoW clone so the backing disk is clean", sourceName)
	}
	if src.HasInstaller {
		return fmt.Errorf("exit recovery mode on %s before deriving a CoW clone", sourceName)
	}
	srcDisk := src.Disk
	if srcDisk != "" && !filepath.IsAbs(srcDisk) && src.Directory != "" {
		srcDisk = filepath.Join(src.Directory, srcDisk)
	}
	if srcDisk == "" {
		return fmt.Errorf("source VM %s has no disk path", sourceName)
	}
	if _, err := os.Stat(srcDisk); err != nil {
		return fmt.Errorf("source disk not found (%s): %w", srcDisk, err)
	}

	// Validate clone name and check for name collisions.
	rep := host.Inspect(cfgCopy.DataRoot)
	nameCheck := reims.ValidateCreateLocalized(reims.CreateOpts{Name: cloneName, CPUs: max(src.CPUs, 1), Memory: src.Memory}, rep, cfgCopy.Locale)
	for _, iss := range nameCheck {
		if iss.Field == "name" {
			return fmt.Errorf("%s", iss.Message)
		}
	}
	if existing, err := c.List(ctx); err == nil {
		for _, vm := range existing {
			if strings.EqualFold(vm.Name, cloneName) {
				return fmt.Errorf("%s", i18n.T(cfgCopy.Locale, "validate.name_taken", cloneName))
			}
		}
	}

	overlayPath := filepath.Join(cfgCopy.ImagesDir(), fmt.Sprintf("cow-%s.qcow2", cloneName))
	if _, err := os.Stat(overlayPath); err == nil {
		return fmt.Errorf("CoW overlay file already exists: %s", overlayPath)
	}

	w := vmstart.LineWriter(func(line string) { a.emitLog(cloneName, line) })
	env := rt.BuildChildEnv(&cfgCopy, *active)
	a.emitLog(cloneName, fmt.Sprintf("Creating CoW overlay for %s backed by %s...", cloneName, filepath.Base(srcDisk)))
	if err := reims.CreateCoWOverlay(ctx, active.QemuImgPath(), env, srcDisk, overlayPath, w, w); err != nil {
		return err
	}

	audio := src.Audio
	network := src.Network
	logs := src.Logs
	capture := src.Capture
	createOpts := reims.CreateOpts{
		Name:           cloneName,
		SourceMode:     "disk",
		Disk:           overlayPath,
		DiskMode:       "in-place",
		DiskController: src.DiskController,
		CPUs:           src.CPUs,
		Memory:         src.Memory,
		Graphics:       src.Graphics,
		GPU:            src.GPU,
		Resolution:     src.Resolution,
		Displays:       src.Displays,
		Capture:        &capture,
		Audio:          &audio,
		Network:        &network,
		Logs:           &logs,
		Start:          false,
	}
	if err := c.Create(ctx, createOpts, w, w); err != nil {
		_ = os.Remove(overlayPath)
		return err
	}
	if postSet, ok := reims.PostCreateSetOpts(createOpts); ok {
		if serr := c.Set(ctx, postSet, w, w); serr != nil {
			a.emitLog(cloneName, fmt.Sprintf("Warning: could not apply clone settings: %v", serr))
		}
	}
	if src.GuestLang != "" || vmstart.HasSavedVMAffinity(src.Directory) {
		if cloned, serr := c.Show(ctx, cloneName); serr == nil && cloned.Directory != "" {
			if src.GuestLang != "" {
				prep, lerr := a.prep(cloneName)
				if lerr == nil {
					lerr = prep.ApplyGuestLang(ctx, cloned.Directory, src.GuestLang, false)
				}
				if lerr != nil {
					a.emitLog(cloneName, fmt.Sprintf("Warning: could not apply clone language (%s): %v", src.GuestLang, lerr))
				}
			}
			if werr := writeVMMacOS(cloned.Directory, readVMMacOS(src.Directory)); werr != nil {
				a.emitLog(cloneName, fmt.Sprintf("Warning: could not copy macOS release: %v", werr))
			}
			if vmstart.HasSavedVMAffinity(src.Directory) {
				if _, aerr := vmstart.SaveVMAffinity(cloned.Directory, vmstart.ReadVMAffinity(src.Directory), rep.LogicalCPUs); aerr != nil {
					a.emitLog(cloneName, fmt.Sprintf("Warning: could not copy CPU affinity setting: %v", aerr))
				}
			}
		}
	}
	a.emitLog(cloneName, fmt.Sprintf("CoW clone %s ready (backing image %s untouched)", cloneName, srcDisk))
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}
