<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/banner-dark.svg" />
      <img src="./.github/readme/banner-light.svg" width="440" alt="Reims-Go" />
    </picture>
  </a>
</p>

<p align="center">
  <strong>A macOS virtual machine for Windows. GPU-accelerated, ready out of the box.</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/macOS-Tahoe%2026-16182e?logo=apple&logoColor=white" alt="macOS Tahoe 26" />
  <img src="https://img.shields.io/badge/host-Windows%2010%20%7C%2011-0078D4?logo=data:image/svg%2bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCI+PHBhdGggZmlsbD0id2hpdGUiIGQ9Ik0wIDMuNCA5LjggMnY5LjRIMHptMTEtMS42TDI0IDB2MTEuM0gxMXpNMCAxMi42aDkuOFYyMkwwIDIwLjZ6bTExIDBoMTNWMjRsLTEzLTEuOHoiLz48L3N2Zz4=" alt="Windows 10 | 11" />
  <a href="https://github.com/Nwflower/Reims-Go/releases"><img src="https://img.shields.io/github/v/release/Nwflower/Reims-Go?label=release&color=3b8cff" alt="release" /></a>
  <a href="https://github.com/Nwflower/Reims-Go/stargazers"><img src="https://img.shields.io/github/stars/Nwflower/Reims-Go?style=flat&label=stars&logo=github&color=ffb86b" alt="GitHub stars" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-ff7a9a" alt="license Apache-2.0" /></a>
  <!-- Go daily list: uncomment after making it; replace %23N with the rank
  <a href="https://github.com/trending/go?since=daily"><img src="https://img.shields.io/badge/Trending-%23N%20Go%20Repo%20of%20the%20Day-00ADD8?logo=go&logoColor=white" alt="GitHub Trending: Go Repo of the Day" /></a>
  -->
</p>

<!-- Official Trendshift badge: uncomment once https://trendshift.io/api/badge/repositories/385884 loads
<p align="center">
  <a href="https://trendshift.io/repositories/385884?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-385884" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/385884" alt="Nwflower%2FReims-Go | Trendshift" width="250" height="55"/></a>
</p>
-->

<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go/releases"><strong>Download</strong></a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="./docs/roadmap.md">Roadmap</a>
</p>

<p align="center">
  <a href="./README.md">简体中文</a> · <strong>English</strong>
</p>

<br />

<p align="center">
  <img src="./.github/readme/hero.webp" width="100%" alt="Reims-Go main window showing the VM page in light mode and the Engine page in dark mode" />
</p>

<br />

Reims-Go is a Windows desktop app for [reims-vgpu](https://github.com/steelbrain/reims-vgpu). Installing the runtime, downloading macOS, creating VMs and using them day to day all happen in one window.

> Early development. Features and UI will keep changing.

## Highlights

- **GPU acceleration**: macOS Metal graphics run on your Windows GPU through Vulkan.
- **Dual-architecture support**: runs macOS 11–26 natively via WHPX (x86-64), and also supports ARM64 macOS 14–27+ on x86-64 Windows via QEMU MTTCG + `reims-vgpu` with direct Apple IPSW downloads and automatic first-boot EACS completion (real-host timing and macOS 27 Guest Tools HFS+ mount pending verification).
- **Nothing to compile**: download one exe and run it. The app installs the runtime for you, and switches to the GitCode mirror when GitHub is unreachable.
- **No typing during install**: installers come straight from Apple. One click in Recovery types the install command, which erases the disk and starts installing.

Once macOS is running:

- Clipboard (including images) and shared folders work both ways; drop files on the window to send them to macOS
- Type with Windows IMEs and emoji directly
- Save a restore point before updates and roll back in one click; clone a stopped VM in seconds
- Close the window and it stays in the tray, with clipboard and sharing still working
- SSH port forwarding and VS Code Remote-SSH; common tasks also work from the command line

For everything else, see the [changelog](./CHANGELOG.md).

## Screenshots

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/host-dark.webp" />
        <img src="./.github/readme/host-light.webp" alt="Engine page" />
      </picture>
      <p align="center"><sub>Engine</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/vm-dark.webp" />
        <img src="./.github/readme/vm-light.webp" alt="Virtual machine page" />
      </picture>
      <p align="center"><sub>Virtual Machine</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/settings-dark.webp" />
        <img src="./.github/readme/settings-light.webp" alt="VM settings" />
      </picture>
      <p align="center"><sub>VM Settings</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/wizard-dark.webp" />
        <img src="./.github/readme/wizard-light.webp" alt="New virtual machine wizard" />
      </picture>
      <p align="center"><sub>New Virtual Machine</sub></p>
    </td>
  </tr>
</table>

## Quick Start

### Requirements

- Windows 10 / 11 (64-bit) with Intel VT-x or AMD-V enabled in BIOS
- A discrete Vulkan GPU, NVIDIA RTX series recommended
- 16 GB of RAM or more
- 150 GB of free disk space, 60 GB at minimum, ideally not on the system drive

### Install and set up

Download `reims-go.exe` from [Releases](https://github.com/Nwflower/Reims-Go/releases) and double-click it.

1. **First launch**: pick a data folder, check your PC and install the runtime. If virtualization is off, turn it on in one click and restart Windows.
2. **Create a VM**: click **+** in the sidebar, choose **Offline installer**, and set CPU, memory and disk size.
3. **Install macOS**: start the VM, then click the keyboard icon in Recovery Terminal to type the install command. When Setup Assistant appears, click **Exit recovery mode**.
4. **Install Guest Tools**: on the macOS desktop, click **Install…** on the Guest Tools row of the VM page, then run the command it shows in macOS Terminal. Clipboard, shared folders and IME input work after that.

<details>
<summary>Command line</summary>

Run `reims-go.exe` with no arguments to open the window, or with a subcommand to run it in the terminal:

```powershell
reims-go doctor | Out-Host                    # Check your PC
reims-go runtime fetch | Out-Host             # Install the runtime
reims-go installer download tahoe | Out-Host       # Download an x86-64 installer (resumable)
reims-go vm create macos-tahoe | Out-Host          # Create an x86-64 VM (WHPX)
reims-go installer ipsw-download latest | Out-Host # Download an ARM64 IPSW firmware (macOS 27+)
reims-go vm create macos-27 --arch arm64 --ipsw latest | Out-Host # Create an ARM64 VM (TCG)
reims-go vm start macos-tahoe | Out-Host           # Start the VM
reims-go vm stop macos-tahoe | Out-Host            # Shut down the VM
```

In PowerShell or cmd, add `| Out-Host` so the terminal waits for the command to finish. `reims-go help` lists every subcommand.

</details>

<details>
<summary>Build from source</summary>

Requires [Go](https://go.dev/dl/), [Node.js](https://nodejs.org), [pnpm](https://pnpm.io) and [Wails](https://wails.io/docs/gettingstarted/installation):

```powershell
git clone https://github.com/Nwflower/Reims-Go
cd Reims-Go
wails build
```

The binary is written to `build\bin\reims-go.exe`.

</details>

## License & Notice

- Reims-Go is licensed under [Apache-2.0](./LICENSE). Runtime components such as QEMU ship as separate programs; their licenses are in [`NOTICE.md`](./NOTICE.md), and every runtime release includes the matching source.
- Reims-Go contains no Apple system files; installers are downloaded from Apple on your machine. **The macOS license only permits virtualization on Apple hardware**, so assess your own compliance on other hardware. This project is not affiliated with Apple Inc.; macOS is a registered trademark of Apple Inc.

## Links

- [LINUX DO](https://linux.do/) — Community forum

<br />

## Star History

<a href="https://www.star-history.com/#Nwflower/Reims-Go&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
  </picture>
</a>
