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
| [`reims-vgpu-win32-arm64-pool.patch`](reims-vgpu-win32-arm64-pool.patch) | `reims-vgpu` (`crates/reims-vgpu`) | 解除 Windows 宿主对 `GuestArch::Arm64` 过滤 Shared pool 的限制，为 `vmapple` ARM64 TCG 开放零拷贝 `POOL` / `POOL_ADDRESSES` / `SURFACE_CACHE_EVERY` / `MANAGED_AT_COPY` | 已在 Win11 x86-64 真机（macOS 27.2.1 `26B131` Metal 3）验证并随 `3731afd-p3` 发布；已提上游 PR [#224](https://github.com/steelbrain/reims-vgpu/pull/224) |
| [`reims-ctl-win32-random-bytes.patch`](reims-ctl-win32-random-bytes.patch) | `reims-vgpu` (`crates/reims-ctl/src/vm.rs`) | 修复 Windows 下打不开 `/dev/urandom` 时回退到低熵时间戳种子的缺陷，改用标准库 `RandomState`（底层调用 `ProcessPrng`）生成 MAC/ROM 随机字节 | `git apply --check` 通过；待编入 `alpha` 验证后提 PR |
| [`reims-ctl-win32-arm64-tcg.patch`](reims-ctl-win32-arm64-tcg.patch) | `reims-vgpu` (`scripts/install-ctl.sh`、`crates/reims-ctl`) | 在 Windows x86-64 上启用 `vmapple-arm64`（MTTCG `tb-size=2048` + `reims-graphics-pci` + `section_ram`）、构建 `qemu-system-aarch64.exe`（含 `--enable-gnutls` 与 DLL 打包）与 `reims-restore.exe`、内嵌 `arm64e` kexts 与 Ambrosia 图形模块，并支持 `REIMS_CTL_QEMU` 多架构解析 | 已在 Win11 x86-64 真机端到端验证（macOS 27.2.1 `26B131` Metal 3 桌面）并随稳定运行时发布；上游 PR [#203](https://github.com/steelbrain/reims-vgpu/pull/203) 已合并 |
| [`reims-restore-win32-sparse-ntfs.patch`](reims-restore-win32-sparse-ntfs.patch) | `reims-vgpu` (`crates/reims-restore`) | 在 Windows NTFS 上创建/复制磁盘镜像前调用 `FSCTL_SET_SPARSE` 并用 `GetCompressedFileSizeW` 统计实际占用，修复 `sync_all()` 在只读句柄上触发 `ERROR_ACCESS_DENIED`（改用 `OpenOptions::new().write(true)`），同时补齐 `USERPROFILE` 缓存回退 | 已在 Win11 NTFS 真机端到端验证（128 GiB 逻辑 / 25.1 GiB 物理）并随稳定运行时发布；上游 PR [#202](https://github.com/steelbrain/reims-vgpu/pull/202) 已合并 |
| [`qemu-whpx-win10-compat.patch`](qemu-whpx-win10-compat.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 修复 Windows 10 19045 上两处 WHPX 必现崩溃（探测 TSC deadline 污染主分区、`WHvResetPartition` 未判空） | 已在 Win10 19045 真机验证并随稳定运行时发布；待提 PR |
| [`qemu-whpx-win10-startup-ipis.patch`](qemu-whpx-win10-startup-ipis.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 在 Win10 开启 `kernel-irqchip` 且多核启动时经 `WHvRequestInterrupt` 转发 INIT/SIPI，避免 XNU 从核卡死（依赖上一项） | 8/12 核冷启动通过；客体软重启待验证，待提 PR |
| [`qemu-whpx-nested-virt-nonfatal.patch`](qemu-whpx-nested-virt-nonfatal.patch) | `vendor/qemu` (`target/i386/whpx/whpx-all.c`) | 部分 Win11 宿主设置嵌套虚拟化属性返回 `0x80370302` 时改为警告并清零特性位，保留 `kernel-irqchip=on` 加速（依赖前两项） | 待编入 `alpha` 并在 Win11 真机验证后提 PR |
| [`qemu-win32-coroutine-fiber-commit.patch`](qemu-win32-coroutine-fiber-commit.patch) | `vendor/qemu` (`util/coroutine-windows.c`) | 改用 `CreateFiberEx(64 KiB, 1 MiB, ...)` 将协程初始提交降至 1/16，并判空与检查 `IsThreadAFiber()`，避免高并发 I/O 时 `SwitchToFiber(NULL)` 崩溃 | `git apply --check` 通过；待编入 `alpha` 真机验证后提 PR |

---

## 待上游化 PR 证据摘要

### 1. `reims-vgpu-win32-unicode-input.patch`
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-vgpu-window`：`native/windows.rs`、`native/sdl_thread/ui.rs`）
- **根因**：SDL3 窗口层未启用文本输入且仅转发 `0x04..=0xE7` 物理扫描码，扫描码为 0 的 `VK_PACKET` 及 `WM_CHAR`/`WM_UNICHAR`/`WM_IME_CHAR`（宿主机 IME、中文、语音与远程输入）全部被丢弃。
- **最小修复**：仅在检测到 `REIMS_GO_INPUT_URL`（限定回环地址）时挂接 `SDL_SetWindowsMessageHook` 异步转发非物理字符，对物理键码路径零影响。

### 1b. `reims-vgpu-win32-arm64-pool.patch`
- **上游 PR**：[`steelbrain/reims-vgpu#224`](https://github.com/steelbrain/reims-vgpu/pull/224)
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-vgpu/src/graphics.rs`、`crates/reims-vgpu/src/graphics/tests.rs`、`docs/graphics-kext/design.md`）
- **根因**：`graphics.rs` 在 Windows 上按 `!cfg!(windows) || config.guest_arch == GuestArch::X86_64` 丢弃了已由 `reims-graphics-pci` 预留的 `shared_pool`，导致 Windows ARM64 TCG 客体无法启用 `POOL`、`POOL_ADDRESSES`、`SURFACE_CACHE_EVERY` 与 `MANAGED_AT_COPY`，每次 Metal 提交都退化为 PCI BAR 2 CPU 拷贝与逐页遍历。
- **最小修复**：移除对 `GuestArch::Arm64` 的 Windows 过滤条件并同步单测期望，使 `vmapple` TCG 与 Linux TCG 一样直接消费零拷贝 Shared pool。

### 2. `reims-ctl-win32-random-bytes.patch`
- **目标**：`steelbrain/reims-vgpu`（`crates/reims-ctl/src/vm.rs:849-864`）
- **根因**：`random_bytes()` 在 `/dev/urandom` 不可用时退回 `纳秒时间 ^ (pid << 64)`。Windows 始终走此分支，导致新 VM 的 MAC 后 3 字节（OpenCore ROM）熵值极低且可预测。
- **最小修复**：改用标准库 `std::collections::hash_map::RandomState`（Windows 上基于 `ProcessPrng`）派生随机字节，不引入额外依赖。

### 3. `reims-ctl-win32-arm64-tcg.patch`
- **上游 PR**：[`steelbrain/reims-vgpu#203`](https://github.com/steelbrain/reims-vgpu/pull/203)
- **目标**：`steelbrain/reims-vgpu`（基线 `3731afd`：`scripts/install-ctl.sh`、`crates/reims-ctl/build.rs`、`src/{host.rs,qemu.rs,install.rs,ipsw.rs,cli.rs,create.rs}`）
- **根因**：上游已支持在 Linux x86-64 上通过 `qemu-system-aarch64` MTTCG + `vmapple` + `Ambrosia` + `reims-graphics-pci` 运行 ARM64 macOS 14–27，但 Windows x86-64 侧被门控为仅支持 `q35-x86_64`（未构建 `aarch64-softmmu` / `--enable-gnutls` / `reims-restore.exe`，未内嵌 `prebuilt-arm64e` 与 `Ambrosia` 图形模块，未给 `vmapple` 传递 Windows `section_ram`）。
- **最小修复**：在 Windows x86-64 上放开 `Profile::VmappleArm64`（保持 `Q35X86_64` 为默认）、为 `vmapple` 启用 `memory-backend-ram,share=on`、按目标架构解析 `REIMS_CTL_QEMU` 同级可执行文件、并在 `install-ctl.sh` 中补齐 `aarch64-softmmu`、`gnutls`/`dtc`、多二进制 DLL 打包与 `reims-restore.exe` 安装。
- **实测证据**：已在 Windows 11 x86-64（Core i7-12700H / RTX 3060 Laptop GPU）以 4 vCPU MTTCG 端到端跑通 macOS 27.2.1（`26B131`，XNU `27.2.0 arm64`）：SIP 保持 `enabled`、`kern.bootargs` 为空、`Graft`/`RgfxGate`/`ReimsGraphics` 三个 kext 加载完成、`system_profiler SPDisplaysDataType` 识别 Metal 3，原生 SSH、Guest Tools 4（`REIMSTOOLS` HFS+ 挂载与 WebDAV 共享）与正常关机均通过。

### 4. `reims-restore-win32-sparse-ntfs.patch`
- **上游 PR**：[`steelbrain/reims-vgpu#202`](https://github.com/steelbrain/reims-vgpu/pull/202)
- **目标**：`steelbrain/reims-vgpu`（基线 `3731afd`：`crates/reims-restore/src/{sys/windows.rs,sys/unix.rs,pipeline.rs,main.rs}`）
- **根因**：Windows NTFS 不会像 Unix 一样自动将 `set_len` 后的未写入区间作为稀疏空洞处理；`reims-restore` 创建 128 GiB `disk.img` 并在 EACS 前复制 `disk.pre-eacs` 会导致物理写入高达 256 GiB，`allocated()` 也直接返回逻辑大小；此外 Windows 上 `FlushFileBuffers`（`File::sync_all()`）要求句柄带写权限，`Files::finish` / `start_again` / `put_aux` 中的 `File::open()?.sync_all()` 必然返回 `os error 5`。
- **最小修复**：通过 `kernel32` 的 `DeviceIoControl(FSCTL_SET_SPARSE)` 标记稀疏文件，用 `GetCompressedFileSizeW` 统计真实占用（零 Cargo 依赖变更），将 `pipeline.rs` 中 3 处只读 `sync_all()` 改为 `OpenOptions::new().write(true).open(...)`，并在 `default_cache()` 中对 Windows 回退读取 `USERPROFILE`。
- **实测证据**：已在 Windows 11 NTFS 真机还原 `UniversalMac_27.2.1_26B131_Restore.ipsw` 并完成 `finish-eacs`：128 GiB 逻辑盘实际物理占用 25.1 GiB，`allocated()` 统计准确，全程无 `os error 5`。

### 5. `qemu-whpx-win10-compat.patch`
- **建议 PR 标题**：`whpx: probe TSC deadline on throwaway partition and guard WHvResetPartition`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`）
- **影响环境**：Windows 10 22H2（Build 19045）启用 WHPX 的 x86-64 宿主。
- **根因**：
  1. `whpx_tsc_deadline_refused()`（`whpx-all.c:3211`）在正式分区上临时创建并删除 vCPU 0，导致随后 `whpx_init_vcpu()` 再次创建 vCPU 0 时 `WHvCreateVirtualProcessor` 必现 `E_INVALIDARG (0x80070057)`。
  2. `whpx_set_registers()`（`whpx-all.c:530`）直接调用 Win11 新增的 `WHvResetPartition` 未判空，Win10 上触发空指针崩溃（`0xc0000005`）。
- **最小修复**：在独立临时分区中完成 TSC deadline 探测并销毁；调用 `WHvResetPartition` 前判空。
- **实测证据**：已在 Windows 10 19045 真机通过多轮冷启动与桌面运行验证。

### 6. `qemu-whpx-win10-startup-ipis.patch`
- **建议 PR 标题**：`whpx: forward INIT/SIPI via WHvRequestInterrupt on legacy Windows 10 with kernel-irqchip`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`，依赖补丁 5）
- **影响环境**：Windows 10 19045 开启 `kernel-irqchip=on` 的多核 macOS 客体。
- **根因**：Win10 内核态 APIC 仿真下，XNU 启动从核发出的第二次 SIPI 可能无法唤醒已 `HLT` 的从核，导致多核启动停住。
- **最小修复**：仅在 `whpx_is_legacy_os() && whpx_irqchip_in_kernel() && ms->smp.max_cpus > 1` 且宿主支持 `X64ApicInitSipiExitTrap` 时捕获 INIT/SIPI 并经 `WHvRequestInterrupt` 转发（忽略 INIT level deassert）。
- **实测证据**：Win10 19045 上 8 核与 12 核冷启动均通过 x2APIC、FileVault、SSH 与图形登录；纯补丁下客体软重启仍待进一步验证。

### 7. `qemu-whpx-nested-virt-nonfatal.patch`
- **建议 PR 标题**：`whpx: make nested virtualization property failure non-fatal`
- **目标**：`steelbrain/qemu-reims-vgpu`（`target/i386/whpx/whpx-all.c`，依赖补丁 5、6）
- **影响环境**：部分 Windows 11 宿主（如 24H2 / Home 或 Core Ultra 200 系列）。
- **根因**：`WHvGetCapability` 报告支持嵌套虚拟化，但设置 `WHvPartitionPropertyCodeNestedVirtualization` 返回 `hr=0x80370302`（`WHV_E_UNKNOWN_PROPERTY`）。原代码将其视为致命错误并中止启动，迫使退回 `kernel-irqchip=off`。
- **最小修复**：改为 `warn_report` 并清零 `Bank1.NestedVirtSupport`，保留 `kernel-irqchip=on` 加速。
- **实测状态**：宿主探测已复现该错误码；含补丁的运行时待真机编译冒烟验证。

### 8. `qemu-win32-coroutine-fiber-commit.patch`
- **建议 PR 标题**：`util/coroutine-windows: reserve 1 MiB stack with 64 KiB initial commit and check fiber creation`
- **目标**：`steelbrain/qemu-reims-vgpu`（`util/coroutine-windows.c`）
- **影响环境**：Windows 10 / 11 高并发磁盘 I/O 与 VA-API 显存提交叠加场景（如登录 Apple ID 触发 iCloud / Spotlight 并发读盘与硬解）。
- **根因**：`qemu_coroutine_new()`（`coroutine-windows.c:78`）调用 `CreateFiber(1 MiB, ...)` 预提交整块 1 MiB 协程栈，提交内存吃紧时返回 `NULL` 且未判空，进入 `SwitchToFiber(NULL)` 触发 `0xc0000005`（读 `0x10`）；`qemu_coroutine_self()` 未检查线程是否已是 Fiber。
- **最小修复**：改用 `CreateFiberEx(64 * 1024, COROUTINE_STACK_SIZE, 0, ...)` 将初始提交降为 64 KiB；用 `IsThreadAFiber()` 复用已有 Fiber；对 `NULL` 打印 `GetLastError()` 并显式 `abort()`。
- **实测状态**：已通过 `git apply --check`，待编入 `alpha` 运行时真机验证。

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
