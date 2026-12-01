# Third-Party Notices

`Reims-Go` itself (Go backend and desktop frontend) is licensed under the Apache
License, Version 2.0 (see `LICENSE`). That license applies to Reims-Go's own code
only and is separate from the portable runtime bundle it invokes as an external
child process.

The portable runtime bundle (`reims-runtime-win-x64-<commit>.tar.zst`) contains
precompiled binaries built from the following upstream open-source projects.
Each runtime release ships the matching source package, `NOTICE.md`, and
`licenses/` (see `docs/portable-runtime-spec.md` §6):

1. **reims-vgpu / reims-ctl / reims-restore**
   - Upstream: https://github.com/steelbrain/reims-vgpu
   - License: `GPL-2.0-or-later OR LGPL-3.0-or-later`
2. **metal2vulkan / metal2vulkan-runtime**
   - Upstream: https://github.com/steelbrain/metal2vulkan
   - License: See upstream repository license
3. **reims-util**
   - Upstream: https://github.com/steelbrain/reims-util
   - License: See upstream repository license
4. **QEMU (qemu-reims-vgpu fork: `qemu-system-x86_64`, `qemu-system-aarch64`, `qemu-img`)**
   - Upstream: https://github.com/steelbrain/qemu-reims-vgpu
   - License: `GPL-2.0-only` / `GPL-2.0-or-later` (and component licenses in QEMU)
5. **MSYS2 CLANG64 runtime libraries, GnuTLS/Nettle/GMP/libfdt, libva, Mesa vaon12**
   - Upstream: https://github.com/msys2/MINGW-packages
   - License: Respective open-source licenses of each packaged DLL (copyleft sources shipped in `reims-runtime-msys2-src-<commit>.tar.zst`)

No Apple proprietary files, macOS installers, recovery images, or SMC keys are
included in this repository or in any runtime bundle.
