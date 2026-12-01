# 上游临时补丁队列与 PR 跟踪（Upstream Patch Queue）

本目录存放**尚未被上游合入的最小兼容性补丁**。补丁的应用顺序与作用仓库以 [`series.txt`](series.txt) 为唯一机器清单，CI（[`.github/workflows/build-runtime.yml`](../.github/workflows/build-runtime.yml)）与本地打包脚本（[`scripts/pack-runtime.ps1`](../scripts/pack-runtime.ps1)）均只读取该文件。

## 维护原则

1. **不长期维护 fork**：所有底层修复优先向上游仓库（[`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) / [`steelbrain/qemu-reims-vgpu`](https://github.com/steelbrain/qemu-reims-vgpu)）提交 PR，目标是补丁队列清零。
2. **人工提 PR，冲突即停**：更新上游基线时由 [`scripts/apply-patch-series.ps1`](../scripts/apply-patch-series.ps1) 按顺序执行 `git apply --check`。已合入上游（反向检查通过）的补丁会自动跳过并开 Issue 提醒退役；遇到冲突时立刻中止构建，不自动改写补丁。
3. **文件格式约束**：所有 `.patch` 文件必须为 **无 BOM、LF 行尾**（由 `.gitattributes` 中的 `*.patch -text` 约束），避免 `git apply` 在 Windows 上失败。
4. **来源透明**：每个运行时包的 `manifest.json` 与 `patches/` 目录必须如实记录实际应用的全部补丁及哈希。

---

## 当前补丁清单

以下顺序与 [`series.txt`](series.txt) 保持一致：

| 补丁文件 | 目标仓库与路径 | 解决的问题 | 当前状态 |
| :--- | :--- | :--- | :--- |
| [`reims-vgpu-cargo-lock.patch`](reims-vgpu-cargo-lock.patch) | `reims-vgpu` (`Cargo.lock`) | 补齐 `metal2vulkan` 三个 crate 的 `source` 锁定信息，使源码包与实际 Cargo 构建逐字节一致 | 仅用于构建可复现；上游补齐 `Cargo.lock` 后删除 |
| [`reims-vgpu-win32-unicode-input.patch`](reims-vgpu-win32-unicode-input.patch) | `reims-vgpu` (`crates/reims-vgpu-window`) | 通过 `SDL_SetWindowsMessageHook` 在设置 `REIMS_GO_INPUT_URL`（仅限 `127.0.0.1`）时转发非物理按键的 `WM_CHAR`/`WM_UNICHAR`/`WM_IME_CHAR`，解决 Windows IME 与中文输入被吞 | 待编入 `alpha` 冒烟验证后提 PR |
| [`reims-ctl-win32-random-bytes.patch`](reims-ctl-win32-random-bytes.patch) | `reims-vgpu` (`crates/reims-ctl/src/vm.rs`) | 修复 Windows 下打不开 `/dev/urandom` 时回退到低熵时间戳种子的缺陷，改用标准库 `RandomState`（底层调用 `ProcessPrng`）生成 MAC/ROM 随机字节 | `git apply --check` 通过；待编入 `alpha` 验证后提 PR |
| [`reims-vgpu-win-arm64-dist.patch`](reims-vgpu-win-arm64-dist.patch) | `reims-vgpu` (`xtask/src/dist/windows.rs`) | 使 `cargo xtask dist` 在 Windows ARM64（MSYS2 `CLANGARM64`）上自动切换 `aarch64-pc-windows-gnullvm` 与 `aarch64-w64-mingw32-clang` | `git apply --check` 通过；待 `windows-11-arm` 构建与真机验证 |
| [`reims-ctl-win-arm64-host.patch`](reims-ctl-win-arm64-host.patch) | `reims-vgpu` (`crates/reims-ctl`, `crates/reims-restore`, `scripts/install-ctl.sh`) | 启用 Windows ARM64 原生 `vmapple-arm64` + WHPX 宿主支持（嵌入 `SET_ARM64E` 与 `ReimsGraphics.elf`、`memory-backend-ram,share=on`、Ambrosia `kvm.plist`、Windows 路径识别、`reims-restore.exe` 与 `CLANGARM64` 构建脚本） | `git apply --check` 通过；待 `windows-11-arm` 构建与真机验证 |
| [`qemu-whpx-win10-compat.patch`](qemu-whpx-win10-compat.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 修复 Windows 10 19045 上两处 WHPX 必现崩溃（探测 TSC deadline 污染主分区、`WHvResetPartition` 未判空） | 已在 Win10 19045 真机验证并随稳定运行时发布；待提 PR |
| [`qemu-whpx-win10-startup-ipis.patch`](qemu-whpx-win10-startup-ipis.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 在 Win10 开启 `kernel-irqchip` 且多核启动时经 `WHvRequestInterrupt` 转发 INIT/SIPI，避免 XNU 从核卡死（依赖上一项） | 8/12 核冷启动通过；客体软重启待验证，待提 PR |
| [`qemu-whpx-nested-virt-nonfatal.patch`](qemu-whpx-nested-virt-nonfatal.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 部分 Win11 宿主设置嵌套虚拟化属性返回 `0x80370302` 时改为警告并清零特性位，保留 `kernel-irqchip=on` 加速（依赖前两项） | 待编入 `alpha` 并在 Win11 真机验证后提 PR |
| [`qemu-win32-coroutine-fiber-commit.patch`](qemu-win32-coroutine-fiber-commit.patch) | `vendor/qemu` (`util/coroutine-windows.c`) | 改用 `CreateFiberEx(64 KiB, 1 MiB, ...)` 将协程初始提交降至 1/16，并判空与检查 `IsThreadAFiber()`，避免高并发 I/O 时 `SwitchToFiber(NULL)` 崩溃 | `git apply --check` 通过；待编入 `alpha` 真机验证后提 PR |
| [`qemu-whpx-arm64-vgic-bases.patch`](qemu-whpx-arm64-vgic-bases.patch) | `vendor/qemu` (`target/arm/whpx/whpx-all.c`, `hw/intc/arm_gicv3_whpx.c`) | 按 `mc->get_vgic_bases()` 动态配置 WHPX ARM64 vGICv3 `GicdBaseAddress` 与 `WHvArm64RegisterGicrBaseGpa`，使 `vmapple`（`0x10000000`/`0x10010000`）不再错配 `virt` 硬编码基址 | `git apply --check` 通过；待真机验证 |
| [`qemu-whpx-arm64-msi-direct.patch`](qemu-whpx-arm64-msi-direct.patch) | `vendor/qemu` (`target/arm/whpx/whpx-all.c`) | 为 ARM64 WHPX 提供 `whpx_send_msi_direct`（返回 `false` 回退 `msix_notify` -> `arm-gicv2m` -> `whpx_gicv3_set_irq`），解除 `qemu-system-aarch64.exe` 链接 `reims-graphics-pci` 时的未定义符号 | `git apply --check` 通过；待真机验证 |
| [`qemu-win-arm64-mingw-setjmp.patch`](qemu-win-arm64-mingw-setjmp.patch) | `vendor/qemu` (`meson.build`, `include/system/os-win32.h`) | 适配 mingw-w64 `326b51ef75c4` 移除 `__mingw_setjmp` 的变更，改用 `_setjmpex(env, NULL)` 搭配 `__mingw_longjmp`（保留无 SEH 栈展开语义），解除 MSYS2 `CLANGARM64` 配置失败 | `git apply --check` 通过；待 `windows-11-arm` CI 验证 |

---

## 待上游化 PR 证据摘要

### 1. `reims-vgpu-win32-unicode-input.patch`
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-vgpu-window`：`native/windows.rs`、`native/sdl_thread/ui.rs`）
- **根因**：SDL3 窗口层未启用文本输入且仅转发 `0x04..=0xE7` 物理扫描码，扫描码为 0 的 `VK_PACKET` 及 `WM_CHAR`/`WM_UNICHAR`/`WM_IME_CHAR`（宿主机 IME、中文、语音与远程输入）全部被丢弃。
- **最小修复**：仅在检测到 `REIMS_GO_INPUT_URL`（限定回环地址）时挂接 `SDL_SetWindowsMessageHook` 异步转发非物理字符，对物理键码路径零影响。

### 2. `reims-ctl-win32-random-bytes.patch`
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-ctl/src/vm.rs:849-864`）
- **根因**：`random_bytes()` 在 `/dev/urandom` 不可用时退回 `纳秒时间 ^ (pid << 64)`。Windows 始终走此分支，导致新 VM 的 MAC 后 3 字节（OpenCore ROM）熵值极低且可预测。
- **最小修复**：改用标准库 `std::collections::hash_map::RandomState`（Windows 上基于 `ProcessPrng`）派生随机字节，不引入额外依赖。

### 3. `qemu-whpx-win10-compat.patch`
- **建议 PR 标题**：`whpx: probe TSC deadline on throwaway partition and guard WHvResetPartition`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`）
- **影响环境**：Windows 10 22H2（Build 19045）启用 WHPX 的 x86-64 宿主。
- **根因**：
  1. `whpx_tsc_deadline_refused()`（`whpx-all.c:3211`）在正式分区上临时创建并删除 vCPU 0，导致随后 `whpx_init_vcpu()` 再次创建 vCPU 0 时 `WHvCreateVirtualProcessor` 必现 `E_INVALIDARG (0x80070057)`。
  2. `whpx_set_registers()`（`whpx-all.c:530`）直接调用 Win11 新增的 `WHvResetPartition` 未判空，Win10 上触发空指针崩溃（`0xc0000005`）。
- **最小修复**：在独立临时分区中完成 TSC deadline 探测并销毁；调用 `WHvResetPartition` 前判空。
- **实测证据**：已在 Windows 10 19045 真机通过多轮冷启动与桌面运行验证。

### 4. `qemu-whpx-win10-startup-ipis.patch`
- **建议 PR 标题**：`whpx: forward INIT/SIPI via WHvRequestInterrupt on legacy Windows 10 with kernel-irqchip`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`，依赖补丁 3）
- **影响环境**：Windows 10 19045 开启 `kernel-irqchip=on` 的多核 macOS 客体。
- **根因**：Win10 内核态 APIC 仿真下，XNU 启动从核发出的第二次 SIPI 可能无法唤醒已 `HLT` 的从核，导致多核启动停住。
- **最小修复**：仅在 `whpx_is_legacy_os() && whpx_irqchip_in_kernel() && ms->smp.max_cpus > 1` 且宿主支持 `X64ApicInitSipiExitTrap` 时捕获 INIT/SIPI 并经 `WHvRequestInterrupt` 转发（忽略 INIT level deassert）。
- **实测证据**：Win10 19045 上 8 核与 12 核冷启动均通过 x2APIC、FileVault、SSH 与图形登录；纯补丁下客体软重启仍待进一步验证。

### 5. `qemu-whpx-nested-virt-nonfatal.patch`
- **建议 PR 标题**：`whpx: make nested virtualization property failure non-fatal`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`，依赖补丁 3、4）
- **影响环境**：部分 Windows 11 宿主（如 24H2 / Home 或 Core Ultra 200 系列）。
- **根因**：`WHvGetCapability` 报告支持嵌套虚拟化，但设置 `WHvPartitionPropertyCodeNestedVirtualization` 返回 `hr=0x80370302`（`WHV_E_UNKNOWN_PROPERTY`）。原代码将其视为致命错误并中止启动，迫使退回 `kernel-irqchip=off`。
- **最小修复**：改为 `warn_report` 并清零 `Bank1.NestedVirtSupport`，保留 `kernel-irqchip=on` 加速。
- **实测状态**：宿主探测已复现该错误码；含补丁的运行时待真机编译冒烟验证。

### 6. `qemu-win32-coroutine-fiber-commit.patch`
- **建议 PR 标题**：`util/coroutine-windows: reserve 1 MiB stack with 64 KiB initial commit and check fiber creation`
- **目标**：`steelbrain/qemu-reims-vgpu`（`util/coroutine-windows.c`）
- **影响环境**：Windows 10 / 11 高并发磁盘 I/O 与 VA-API 显存提交叠加场景（如登录 Apple ID 触发 iCloud / Spotlight 并发读盘与硬解）。
- **根因**：`qemu_coroutine_new()`（`coroutine-windows.c:78`）调用 `CreateFiber(1 MiB, ...)` 预提交整块 1 MiB 协程栈，提交内存吃紧时返回 `NULL` 且未判空，进入 `SwitchToFiber(NULL)` 触发 `0xc0000005`（读 `0x10`）；`qemu_coroutine_self()` 未检查线程是否已是 Fiber。
- **最小修复**：改用 `CreateFiberEx(64 * 1024, COROUTINE_STACK_SIZE, 0, ...)` 将初始提交降为 64 KiB；用 `IsThreadAFiber()` 复用已有 Fiber；对 `NULL` 打印 `GetLastError()` 并显式 `abort()`。
- **实测状态**：已通过 `git apply --check`，待编入 `alpha` 运行时真机验证。

### 7. `reims-vgpu-win-arm64-dist.patch`
- **目标**：`steelbrain/reims-vgpu`（`xtask/src/dist/windows.rs:54-61`，基线 commit `3731afd`）
- **根因**：`TARGET` 与 `CC` 硬编码为 `x86_64-pc-windows-gnullvm` / `x86_64-w64-mingw32-clang`，在 Windows ARM64 MSYS2 `CLANGARM64` 环境下无法产出 ARM64 `libreims_vgpu.a` / `libreims_vgpu.dll`。
- **最小修复**：按 `#[cfg(target_arch = "aarch64")]` 切换 `aarch64-pc-windows-gnullvm` 与 `aarch64-w64-mingw32-clang`，并更新对应单元测试。
- **实测状态**：`git apply --check` 通过；待 `windows-11-arm` 构建与真机验证。

### 8. `reims-ctl-win-arm64-host.patch`
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-ctl/build.rs`、`crates/reims-ctl/src/{host,qemu,runtime,ipsw,update}.rs`、`crates/reims-restore/src/{main.rs,pipeline.rs,sys/{unix,windows}.rs}`、`scripts/install-ctl.sh`，基线 commit `3731afd`）
- **根因**：`reims-ctl` 在 Windows 上仅启用 `q35-x86_64` 且跳过 `SET_ARM64E` / `AMBROSIA_MODULE`；`vmapple` 未对 Windows 发射 `memory-backend-ram,share=on` 与 Ambrosia `kvm.plist`（用于规避 XNU `ISV=0` MMIO 指令触发 WHPX `assert(isv)`）；`reims-restore` CLI 信号处理直接调用 Unix 专有的 `libc::_exit`，且在 Windows NTFS 上创建磁盘镜像未标记 `FSCTL_SET_SPARSE`；`install-ctl.sh` 未识别 `CLANGARM64`。
- **最小修复**：启用 `(Os::Windows, Arch::Aarch64) => [Profile::VmappleArm64]`（`whpx`、`qemu-system-aarch64.exe`、`section_ram`、`kvm.plist`），补齐 Windows 路径识别、`reims-restore.exe` 跨平台中断处理与 NTFS 稀疏文件（`FSCTL_SET_SPARSE` + `GetCompressedFileSizeW`）及 `CLANGARM64` 安装路径。
- **实测状态**：`git apply --check` 通过；待 `windows-11-arm` 构建与真机验证。

### 9. `qemu-whpx-arm64-vgic-bases.patch`
- **建议 PR 标题**：`whpx/arm: honour MachineClass::get_vgic_bases for vGICv3 distributor and redistributor`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/arm/whpx/whpx-all.c:960-966`、`hw/intc/arm_gicv3_whpx.c:186-194`，基线 commit `4571bc5f`）
- **根因**：WHPX ARM64 后端硬编码 `virt` 机型的 `GICD=0x08000000` 与 `GICR=0x080A0000`，而 `vmapple`（`hw/vmapple/vmapple.c:119-120,725-731,809`）将 GICD/GICR 分别置于 `0x10000000` 与 `0x10010000` 并已实现 `mc->get_vgic_bases`。
- **最小修复**：参照 `target/arm/hvf/hvf.c:1370-1390` 调用 `mc->get_vgic_bases(ms, &dist_base, &redist_base)` 配置 `GicdBaseAddress` 与各 vCPU `WHvArm64RegisterGicrBaseGpa`，保留 `0x08000000`/`0x080A0000` 作为默认回退。
- **实测状态**：`git apply --check` 通过；待真机验证。

### 10. `qemu-whpx-arm64-msi-direct.patch`
- **建议 PR 标题**：`whpx/arm: provide whpx_send_msi_direct stub falling back to msix_notify`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/arm/whpx/whpx-all.c`，基线 commit `4571bc5f`）
- **根因**：`hw/display/reims-graphics-pci.c` 在 `CONFIG_WHPX` 下调用 `whpx_send_msi_direct()`（声明于 `include/system/whpx.h:39`），但该函数仅在 `target/i386/whpx/whpx-apic.c` 定义，导致 `qemu-system-aarch64.exe` 开启 `--enable-whpx --enable-reims-vgpu` 时链接失败。
- **最小修复**：在 `target/arm/whpx/whpx-all.c` 实现返回 `false` 的 `whpx_send_msi_direct`，按接口约定回退到 `msix_notify` -> `arm-gicv2m` -> `whpx_gicv3_set_irq`。
- **实测状态**：`git apply --check` 通过；待真机验证。

### 11. `qemu-win-arm64-mingw-setjmp.patch`
- **建议 PR 标题**：`win32/arm64: use _setjmpex(env, NULL) instead of removed __mingw_setjmp`
- **目标**：`steelbrain/qemu-reims-vgpu`（`meson.build:3217-3236`、`include/system/os-win32.h:64-72`，基线 commit `4571bc5f`）
- **影响环境**：使用 mingw-w64 14.0.0（含提交 `326b51ef75c4`，2026-11-11）的 MSYS2 `CLANGARM64` 宿主。
- **根因**：mingw-w64 `326b51ef75c4` 移除了 `libmingwex.a` 中的 ARM/AArch64 `__mingw_setjmp`（因 `_setjmpex(env, NULL)` 已提供等价的无 SEH 栈帧行为），导致 QEMU `meson.build` 在 `windows-arm64` 上探测 `mingw setjmp and longjmp` 链接失败。
- **最小修复**：在 `meson.build` 链接测试与 `include/system/os-win32.h` 的 `#if defined(__aarch64__)` 分支将 `__mingw_setjmp(env)` 替换为 `_setjmpex(env, NULL)`，继续搭配 `__mingw_longjmp`（签名与 `<setjmp.h>` 一致）避免 SEH 栈展开；对 x86-64 路径零影响。
- **实测状态**：`git apply --check` 与反向检查通过；待 `windows-11-arm` CI 完整构建验证。

---

## 关注中的上游 PR 与演进

跟踪仓库：[`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) 与 [`steelbrain/reims-util`](https://github.com/steelbrain/reims-util)。

| 上游方向 / PR | 价值与影响 | 合入后的跟进动作 |
| :--- | :--- | :--- |
| `#153` 图形呈现 | Windows NVIDIA MAILBOX/FIFO 首帧优化，改善高帧率与首帧延迟 | 随每日 `alpha` 构建进入冒烟验证 |
| `#152` 平台层 | 原生 Windows Vulkan 后端，降低图形适配开销 | 升级运行时并对比帧率与稳定性 |
| `#107` 图形内存 | 采样纹理回读就地消费，减少内存拷贝 | 随运行时升级纳入 |
| `#123` 窗口体验 | `Ctrl+Alt+Enter` 运行中热切全屏 | 同步界面快捷键提示 |
| `#172` 窗口体验 | Windows 拖动窗口动态贴合，消除缩放黑边 | 验证多显示器与高 DPI 缩放 |
| `Win → Command` | 自由指针模式下 Windows 键映射 macOS Command | 合入后移除前端相关提示 |
| `reims-util` 语言参数 | 支持 `opencore --lang` 并在重建 OpenCore 时保留 `prev-lang:kbd` | 合入后可逐步简化本仓 `internal/opencore` 补丁重写 |

---

## 补丁退役检查表

当上游合入等价修复（每日构建会自动跳过该补丁并开 Issue 提醒）后，按以下步骤清理：

1. 删除 `patches/` 下对应的 `.patch` 文件，并同步更新 [`series.txt`](series.txt) 与本文件。
2. 等待次日定时构建或手动触发 [`.github/workflows/build-runtime.yml`](../.github/workflows/build-runtime.yml) 产出新的 `alpha` 运行时。
3. 在真实宿主运行 [`scripts/smoke-runtime.ps1`](../scripts/smoke-runtime.ps1) 完成冒烟并人工确认后，将对应 Release 升级为 `stable`。
