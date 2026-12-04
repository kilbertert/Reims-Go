package guesttools

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Nwflower/reims-go/internal/installer"
)

const (
	ToolsVolumeName = "REIMSTOOLS"
	InstallCommand  = "sh /Volumes/REIMSTOOLS/Install-Reims-Tools.command"
)

// BuildToolsDiskImage creates a small read-only HFS+ disk image ("REIMSTOOLS")
// containing the per-VM Bearer token config, Guest Tools 4 POSIX agent script
// (text + PNG image clipboard with long-poll, WebDAV live mount with fallback
// sync, and caffeinate prevent-sleep daemon), plus install/uninstall/pmset scripts.
func BuildToolsDiskImage(outPath string, cfg VMConfig) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	confBytes := []byte(fmt.Sprintf("REIMS_HOST_URL=\"http://10.0.2.2:%d\"\nREIMS_HOST_PORT=\"%d\"\nREIMS_TOKEN=\"%s\"\nREIMS_VM=\"%s\"\n",
		cfg.Port, cfg.Port, cfg.Token, cfg.VMName))
	agentBytes := GuestAgentScript()
	installBytes := GuestInstallScript()
	uninstallBytes := GuestUninstallScript()
	pmsetBytes := GuestPmsetScript()

	files := []installer.HFSFile{
		{
			Name: "config",
			Mode: 0o100644,
			Size: int64(len(confBytes)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(confBytes)), nil },
		},
		{
			Name: "guest-tools.sh",
			Mode: 0o100755,
			Size: int64(len(agentBytes)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(agentBytes)), nil },
		},
		{
			Name: "Install-Reims-Tools.command",
			Mode: 0o100755,
			Size: int64(len(installBytes)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(installBytes)), nil },
		},
		{
			Name: "Uninstall-Reims-Tools.command",
			Mode: 0o100755,
			Size: int64(len(uninstallBytes)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(uninstallBytes)), nil },
		},
		{
			Name: "Apply-Prevent-Sleep-pmset.command",
			Mode: 0o100755,
			Size: int64(len(pmsetBytes)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(pmsetBytes)), nil },
		},
	}
	return installer.BuildHFSPlusDiskImage(outPath, ToolsVolumeName, files)
}

// GuestAgentScript returns the Guest Tools 4 stock-macOS POSIX shell daemon
// (no Xcode or Python required):
//   - Two-way UTF-8 text + PNG screenshot clipboard with server long-polling
//   - Zero-duplication WebDAV shared folder mount (~/Desktop/ReimsShare) with automatic sync fallback
//   - Host-controlled read-only Windows fixed-drive mounts with automatic unmount
//   - Live host-controlled prevent-sleep guard via `caffeinate -dims` (no sudo required)
func GuestAgentScript() []byte {
	return []byte(`#!/bin/sh
# Reims Guest Tools 4: clipboard, WebDAV share, read-only Windows drives, prevent-sleep.
set -u

# Force UTF-8 for macOS pbpaste/pbcopy under launchd (otherwise Simplified
# Chinese macOS defaults __CF_USER_TEXT_ENCODING to GB18030/GBK, causing
# mojibake when decoded as UTF-8 on Windows).
export LANG="en_US.UTF-8"
export LC_ALL="en_US.UTF-8"
export __CF_USER_TEXT_ENCODING="0x$(printf '%X' "$(id -u)"):0x08000100:0x08000100"

APP_DIR="$HOME/Library/Application Support/ReimsGuestTools"
CONF="$APP_DIR/config"
SHARE_SYNC="$HOME/ReimsShare"
SHARE_MOUNT="$HOME/ReimsShareMount"
DRIVE_MOUNT_ROOT="$HOME/ReimsWindowsDrives"
DESKTOP_LINK="$HOME/Desktop/ReimsShare"
TMP_DIR="$APP_DIR/tmp"
INJECT_LOCK="$TMP_DIR/injecting"
mkdir -p "$APP_DIR" "$SHARE_SYNC" "$SHARE_MOUNT" "$DRIVE_MOUNT_ROOT" "$TMP_DIR"
rm -f "$INJECT_LOCK" 2>/dev/null || true

CAFFEINATE_PID=""
TEXT_INPUT_PID=""

cleanup() {
    if [ -n "$CAFFEINATE_PID" ]; then
        kill "$CAFFEINATE_PID" 2>/dev/null || true
    fi
    if [ -n "$TEXT_INPUT_PID" ]; then
        kill "$TEXT_INPUT_PID" 2>/dev/null || true
    fi
    rm -f "$INJECT_LOCK" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

load_conf() {
    if [ -f "/Volumes/REIMSTOOLS/config" ]; then
        cp "/Volumes/REIMSTOOLS/config" "$CONF" 2>/dev/null || true
        chmod 600 "$CONF" 2>/dev/null || true
    fi
    if [ -f "$CONF" ]; then
        # shellcheck disable=SC1090
        . "$CONF"
    fi
}

REIMS_HOST_URL=""
REIMS_HOST_PORT=""
REIMS_TOKEN=""
REIMS_VM=""
load_conf

urlencode() {
    LC_ALL=C awk 'BEGIN {
        for (i = 0; i < 256; i++) ord[sprintf("%c", i)] = i
        s = ARGV[1]
        out = ""
        for (i = 1; i <= length(s); i++) {
            c = substr(s, i, 1)
            if (c ~ /[A-Za-z0-9._~\/-]/) out = out c
            else out = out sprintf("%%%02X", ord[c])
        }
        printf "%s", out
    }' "$1"
}

hash_file() {
    shasum -a 256 "$1" 2>/dev/null | awk '{print $1}'
}

hash_png_file() {
    # Matches server payloadHash(ClipPNG): sha256("png:" + bytes)
    { printf 'png:'; cat "$1"; } | shasum -a 256 2>/dev/null | awk '{print $1}'
}

update_desktop_link() {
    target="$1"
    if [ -L "$DESKTOP_LINK" ]; then
        cur=$(readlink "$DESKTOP_LINK" 2>/dev/null || true)
        [ "$cur" = "$target" ] && return 0
        rm -f "$DESKTOP_LINK" 2>/dev/null || true
    elif [ -e "$DESKTOP_LINK" ]; then
        return 0
    fi
    ln -s "$target" "$DESKTOP_LINK" 2>/dev/null || true
}

is_webdav_mounted() {
    mount 2>/dev/null | grep -F "on $SHARE_MOUNT (" >/dev/null 2>&1
}

mount_mode="sync"

ensure_webdav_mount() {
    [ -n "$REIMS_HOST_URL" ] && [ -n "$REIMS_TOKEN" ] && [ -n "$REIMS_VM" ] || return 0
    if is_webdav_mounted; then
        mount_mode="webdav"
        update_desktop_link "$SHARE_MOUNT"
        return 0
    fi
    if ! command -v mount_webdav >/dev/null 2>&1; then
        mount_mode="sync"
        update_desktop_link "$SHARE_SYNC"
        return 0
    fi
    host_addr=${REIMS_HOST_URL#http://}
    host_addr=${host_addr#https://}
    host_addr=${host_addr%/}
    dav_url="http://reims:${REIMS_TOKEN}@${host_addr}/dav/${REIMS_VM}/"
    mkdir -p "$SHARE_MOUNT"
    if mount_webdav -v "ReimsShare" "$dav_url" "$SHARE_MOUNT" >/dev/null 2>&1 || \
       mount_webdav "$dav_url" "$SHARE_MOUNT" >/dev/null 2>&1; then
        mount_mode="webdav"
        update_desktop_link "$SHARE_MOUNT"
    else
        mount_mode="sync"
        update_desktop_link "$SHARE_SYNC"
    fi
}

sleep_active="false"

is_drive_mounted() {
    mount 2>/dev/null | grep -F "on $1 (" >/dev/null 2>&1
}

update_drive_link() {
    letter="$1"
    mount_point="$DRIVE_MOUNT_ROOT/$letter"
    link="$HOME/Desktop/Windows $letter"
    if [ -L "$link" ]; then
        [ "$(readlink "$link" 2>/dev/null || true)" = "$mount_point" ] && return 0
        rm -f "$link" 2>/dev/null || true
    elif [ -e "$link" ]; then
        return 0
    fi
    ln -s "$mount_point" "$link" 2>/dev/null || true
}

remove_drive_link() {
    letter="$1"
    mount_point="$DRIVE_MOUNT_ROOT/$letter"
    link="$HOME/Desktop/Windows $letter"
    if [ -L "$link" ] && [ "$(readlink "$link" 2>/dev/null || true)" = "$mount_point" ]; then
        rm -f "$link" 2>/dev/null || true
    fi
}

unmount_drive() {
    letter="$1"
    mount_point="$DRIVE_MOUNT_ROOT/$letter"
    if is_drive_mounted "$mount_point"; then
        umount "$mount_point" >/dev/null 2>&1 || true
    fi
    remove_drive_link "$letter"
    if ! is_drive_mounted "$mount_point"; then
        rmdir "$mount_point" 2>/dev/null || true
    fi
}

mount_drive() {
    letter="$1"
    mount_point="$DRIVE_MOUNT_ROOT/$letter"
    if is_drive_mounted "$mount_point"; then
        update_drive_link "$letter"
        return 0
    fi
    command -v mount_webdav >/dev/null 2>&1 || return 0
    host_addr=${REIMS_HOST_URL#http://}
    host_addr=${host_addr#https://}
    host_addr=${host_addr%/}
    dav_url="http://reims:${REIMS_TOKEN}@${host_addr}/dav/${REIMS_VM}/drives/${letter}/"
    mkdir -p "$mount_point"
    # Prefer a client read-only mount where supported; the host remains the authority.
    if mount_webdav -o ro -v "Windows $letter" "$dav_url" "$mount_point" >/dev/null 2>&1 || \
       mount_webdav -o ro "$dav_url" "$mount_point" >/dev/null 2>&1 || \
       mount_webdav -v "Windows $letter" "$dav_url" "$mount_point" >/dev/null 2>&1 || \
       mount_webdav "$dav_url" "$mount_point" >/dev/null 2>&1; then
        update_drive_link "$letter"
    fi
}

sync_drive_mounts() {
    cfg_json="$1"
    desired=$(printf '%s\n' "$cfg_json" | \
        sed -n 's/.*"shared_drives"[[:space:]]*:[[:space:]]*\[\([^]]*\)\].*/\1/p' | \
        tr ',' '\n' | sed -n 's/^[[:space:]]*"\([A-Z]\)"[[:space:]]*$/\1/p' | tr '\n' ' ')
    for mount_point in "$DRIVE_MOUNT_ROOT"/*; do
        [ -d "$mount_point" ] || continue
        letter=${mount_point##*/}
        case " $desired " in
            *" $letter "*) ;;
            *) unmount_drive "$letter" ;;
        esac
    done
    for letter in $desired; do
        mount_drive "$letter"
    done
}

apply_host_config() {
    [ -n "$REIMS_HOST_URL" ] && [ -n "$REIMS_TOKEN" ] || return 0
    cfg_json=$(curl -fsS -m 3 -H "Authorization: Bearer $REIMS_TOKEN" "$REIMS_HOST_URL/v1/config" 2>/dev/null || true)
    [ -n "$cfg_json" ] || return 0
    sync_drive_mounts "$cfg_json"
    if printf '%s' "$cfg_json" | grep -q '"clipboard_enabled"[[:space:]]*:[[:space:]]*false'; then
        clip_enabled="0"
    else
        clip_enabled="1"
    fi
    if printf '%s' "$cfg_json" | grep -q '"prevent_sleep"[[:space:]]*:[[:space:]]*true'; then
        if [ -z "$CAFFEINATE_PID" ] || ! kill -0 "$CAFFEINATE_PID" 2>/dev/null; then
            if command -v caffeinate >/dev/null 2>&1; then
                caffeinate -dims >/dev/null 2>&1 &
                CAFFEINATE_PID=$!
            fi
        fi
        if [ -n "$CAFFEINATE_PID" ] && kill -0 "$CAFFEINATE_PID" 2>/dev/null; then
            sleep_active="true"
        else
            sleep_active="false"
        fi
    else
        if [ -n "$CAFFEINATE_PID" ]; then
            kill "$CAFFEINATE_PID" 2>/dev/null || true
            CAFFEINATE_PID=""
        fi
        sleep_active="false"
    fi
}

report_status() {
    [ -n "$REIMS_HOST_URL" ] && [ -n "$REIMS_TOKEN" ] || return 0
    curl -fsS -m 3 -X POST \
        -H "Authorization: Bearer $REIMS_TOKEN" \
        -H "Content-Type: application/json" \
        -d "{\"mount_mode\":\"$mount_mode\",\"sleep_active\":$sleep_active,\"agent_version\":6}" \
        "$REIMS_HOST_URL/v1/status" >/dev/null 2>&1 || true
}

ARCH=$(uname -m 2>/dev/null || echo x86_64)
if [ "$ARCH" = "arm64" ]; then
    CLIP_POLL_WAIT=6
    IMAGE_PROBE_EVERY=6
    HOST_CFG_EVERY=8
else
    CLIP_POLL_WAIT=2
    IMAGE_PROBE_EVERY=3
    HOST_CFG_EVERY=5
fi

read_local_clipboard() {
    out_file="$1"
    probe_images="${2:-0}"
    # Fast path: pbpaste is a lightweight native binary and handles all text
    # clipboards without spawning osascript (which triggers heavy OSA/secinitd/
    # tccd cascades, especially under ARM64 TCG emulation).
    pbpaste >"$out_file" 2>/dev/null || : >"$out_file"
    if [ -s "$out_file" ] || [ "$probe_images" != "1" ]; then
        echo "text"
        return 0
    fi
    # Slow path: only inspect image clipboards via osascript when pbpaste is
    # empty and this tick is scheduled for an image probe.
    cinfo=$(osascript -e 'clipboard info' 2>/dev/null || true)
    case "$cinfo" in
        *PNGf*)
            rm -f "$out_file"
            if osascript -e "set fp to open for access POSIX file \"$out_file\" with write permission" \
                         -e "set eof fp to 0" \
                         -e "write (the clipboard as «class PNGf») to fp" \
                         -e "close access fp" >/dev/null 2>&1 && [ -s "$out_file" ]; then
                echo "png"
                return 0
            fi
            ;;
        *TIFF*)
            tiff_tmp="$TMP_DIR/clip_in.tiff"
            rm -f "$tiff_tmp" "$out_file"
            if osascript -e "set fp to open for access POSIX file \"$tiff_tmp\" with write permission" \
                         -e "set eof fp to 0" \
                         -e "write (the clipboard as TIFF picture) to fp" \
                         -e "close access fp" >/dev/null 2>&1 && [ -s "$tiff_tmp" ]; then
                if sips -s format png "$tiff_tmp" --out "$out_file" >/dev/null 2>&1 && [ -s "$out_file" ]; then
                    rm -f "$tiff_tmp"
                    echo "png"
                    return 0
                fi
            fi
            rm -f "$tiff_tmp"
            ;;
    esac
    : >"$out_file"
    echo "text"
}

write_local_png() {
    in_file="$1"
    osascript -e "set the clipboard to (read (POSIX file \"$in_file\") as «class PNGf»)" >/dev/null 2>&1 || true
}

last_clip_hash=""
last_clip_kind="text"
clip_enabled="1"
tick=0
TAB=$(printf '\t')

sync_clipboard() {
    [ -n "$REIMS_HOST_URL" ] && [ -n "$REIMS_TOKEN" ] || return 0
    if [ -f "$INJECT_LOCK" ]; then
        sleep 1
        return 0
    fi
    clip_in="$TMP_DIR/clip_in"
    clip_out="$TMP_DIR/clip_out"
    hdr_out="$TMP_DIR/clip_hdr"

    probe_images=0
    if [ $((tick % IMAGE_PROBE_EVERY)) -eq 0 ]; then
        probe_images=1
    fi
    local_kind=$(read_local_clipboard "$clip_in" "$probe_images")
    if [ "$probe_images" -eq 0 ] && [ "$last_clip_kind" = "png" ] && [ ! -s "$clip_in" ]; then
        # Preserve active PNG clipboard state between image-probe ticks without
        # spawning osascript on every loop iteration.
        local_kind="png"
        cur_hash="$last_clip_hash"
    elif [ "$local_kind" = "png" ]; then
        cur_hash=$(hash_png_file "$clip_in")
    else
        cur_hash=$(hash_file "$clip_in")
    fi

    if [ -n "$last_clip_hash" ] && [ "$cur_hash" != "$last_clip_hash" ]; then
        ct="text/plain; charset=utf-8"
        [ "$local_kind" = "png" ] && ct="image/png"
        if curl -fsS -m 5 -X POST \
            -H "Authorization: Bearer $REIMS_TOKEN" \
            -H "Content-Type: $ct" \
            --data-binary "@$clip_in" \
            "$REIMS_HOST_URL/v1/clipboard" >/dev/null 2>&1; then
            last_clip_hash="$cur_hash"
            last_clip_kind="$local_kind"
        fi
        return 0
    fi

    # Long-poll: host changes return immediately (~150ms), idle stays quiet.
    poll_max=$((CLIP_POLL_WAIT + 4))
    code=$(curl -sS -m "$poll_max" -D "$hdr_out" -o "$clip_out" -w '%{http_code}' \
        -H "Authorization: Bearer $REIMS_TOKEN" \
        "$REIMS_HOST_URL/v1/clipboard?since=$last_clip_hash&wait=$CLIP_POLL_WAIT&accept=image" 2>/dev/null || echo "000")
    if [ "$code" = "200" ]; then
        new_hash=$(awk 'tolower($1)=="x-clip-hash:" {gsub(/\r/,"",$2); print $2; exit}' "$hdr_out")
        new_kind=$(awk 'tolower($1)=="x-clip-kind:" {gsub(/\r/,"",$2); print tolower($2); exit}' "$hdr_out")
        [ -n "$new_kind" ] || new_kind="text"
        if [ -n "$new_hash" ] && [ "$new_hash" != "$cur_hash" ]; then
            if [ "$new_kind" = "png" ]; then
                write_local_png "$clip_out"
            else
                pbcopy <"$clip_out" 2>/dev/null || true
            fi
            last_clip_hash="$new_hash"
            last_clip_kind="$new_kind"
        elif [ -n "$new_hash" ]; then
            last_clip_hash="$new_hash"
            last_clip_kind="$new_kind"
        fi
    elif [ "$code" = "503" ]; then
        # Feature disabled on host: back off instead of busy-looping (M11).
        sleep 5
    elif [ "$code" = "304" ] && [ -z "$last_clip_hash" ]; then
        last_clip_hash="$cur_hash"
        last_clip_kind="$local_kind"
    elif [ "$code" = "000" ]; then
        sleep 2
    fi
}

sync_files() {
    [ "$mount_mode" = "webdav" ] && return 0
    [ -n "$REIMS_HOST_URL" ] && [ -n "$REIMS_TOKEN" ] || return 0
    remote_list="$TMP_DIR/remote_files.tsv"
    if ! curl -fsS -m 5 \
        -H "Authorization: Bearer $REIMS_TOKEN" \
        "$REIMS_HOST_URL/v1/files" -o "$remote_list" 2>/dev/null; then
        return 0
    fi

    # 1. Host -> Guest (download new or strictly newer files)
    while IFS="$TAB" read -r rmtime rsize rrel; do
        [ -n "$rrel" ] || continue
        local_path="$SHARE_SYNC/$rrel"
        need_dl=0
        if [ ! -f "$local_path" ]; then
            need_dl=1
        else
            lmtime=$(stat -f '%m' "$local_path" 2>/dev/null || echo 0)
            if [ "$rmtime" -gt $((lmtime + 2)) ]; then
                need_dl=1
            fi
        fi
        if [ "$need_dl" -eq 1 ]; then
            mkdir -p "$(dirname "$local_path")"
            enc=$(urlencode "$rrel")
            dl_tmp="$TMP_DIR/dl.part"
            if curl -fsS -m 60 \
                -H "Authorization: Bearer $REIMS_TOKEN" \
                "$REIMS_HOST_URL/v1/file?path=$enc" -o "$dl_tmp" 2>/dev/null; then
                mv -f "$dl_tmp" "$local_path"
                touch -d "@$rmtime" "$local_path" 2>/dev/null || true
            else
                rm -f "$dl_tmp"
            fi
        fi
    done <"$remote_list"

    # 2. Guest -> Host (upload new or strictly newer files)
    find "$SHARE_SYNC" -type f ! -name '.*' ! -path '*/.*' 2>/dev/null | while IFS= read -r fpath; do
        rel=${fpath#"$SHARE_SYNC/"}
        [ -n "$rel" ] || continue
        lmtime=$(stat -f '%m' "$fpath" 2>/dev/null || echo 0)
        lsize=$(stat -f '%z' "$fpath" 2>/dev/null || echo 0)
        [ "$lsize" -le 268435456 ] || continue
        rmtime=$(awk -F '\t' -v p="$rel" '$3==p {print $1; exit}' "$remote_list")
        [ -n "$rmtime" ] || rmtime=0
        if [ "$lmtime" -gt $((rmtime + 2)) ]; then
            enc=$(urlencode "$rel")
            curl -fsS -m 60 -X PUT \
                -H "Authorization: Bearer $REIMS_TOKEN" \
                --data-binary "@$fpath" \
                "$REIMS_HOST_URL/v1/file?path=$enc&mtime=$lmtime" >/dev/null 2>&1 || true
        fi
    done
}

text_input_loop() {
    hdr="$TMP_DIR/txt_hdr"
    body="$TMP_DIR/txt_body"
    bak="$TMP_DIR/txt_clip_bak"
    cur_chk="$TMP_DIR/txt_clip_chk"
    while :; do
        load_conf
        if [ -z "$REIMS_HOST_URL" ] || [ -z "$REIMS_TOKEN" ]; then
            sleep 2
            continue
        fi
        code=$(curl -sS -m 30 -D "$hdr" -o "$body" -w '%{http_code}' \
            -H "Authorization: Bearer $REIMS_TOKEN" \
            "$REIMS_HOST_URL/v1/text-input?wait=25" 2>/dev/null || echo "000")
        if [ "$code" = "200" ]; then
            input_id=$(awk 'tolower($1)=="x-input-id:" {gsub(/\r/,"",$2); print $2; exit}' "$hdr")
            : > "$INJECT_LOCK"
            pbpaste >"$bak" 2>/dev/null || : >"$bak"
            pbcopy <"$body" 2>/dev/null || true
            inj_hash=$(hash_file "$body")
            if [ -n "$input_id" ]; then
                curl -fsS -m 8 -X POST \
                    -H "Authorization: Bearer $REIMS_TOKEN" \
                    "$REIMS_HOST_URL/v1/text-input/ack?id=$input_id" >/dev/null 2>&1 || true
            fi
            # Restore prior text clipboard unless user copied something else during paste.
            pbpaste >"$cur_chk" 2>/dev/null || : >"$cur_chk"
            cur_after=$(hash_file "$cur_chk")
            if [ "$cur_after" = "$inj_hash" ] && [ -s "$bak" ]; then
                pbcopy <"$bak" 2>/dev/null || true
            fi
            rm -f "$INJECT_LOCK" 2>/dev/null || true
        elif [ "$code" != "204" ]; then
            sleep 1
        fi
    done
}

text_input_loop &
TEXT_INPUT_PID=$!

while :; do
    if [ $((tick % HOST_CFG_EVERY)) -eq 0 ]; then
        load_conf
        ensure_webdav_mount
        apply_host_config
        report_status
    fi
    if [ "$clip_enabled" = "1" ]; then
        sync_clipboard
    else
        sleep 3
    fi
    if [ "$mount_mode" != "webdav" ] && [ $((tick % 2)) -eq 0 ]; then
        sync_files
    fi
    tick=$((tick + 1))
done
`)
}

// GuestInstallScript returns the double-clickable / one-command installer script
// placed on /Volumes/REIMSTOOLS.
func GuestInstallScript() []byte {
	return []byte(`#!/bin/sh
set -e

SRC="/Volumes/REIMSTOOLS"
APP_DIR="$HOME/Library/Application Support/ReimsGuestTools"
PLIST="$HOME/Library/LaunchAgents/com.reimsgo.guest-tools.plist"
SHARE_SYNC="$HOME/ReimsShare"
SHARE_MOUNT="$HOME/ReimsShareMount"

if [ ! -f "$SRC/config" ] || [ ! -f "$SRC/guest-tools.sh" ]; then
    echo "REIMSTOOLS volume not found at $SRC" >&2
    exit 1
fi

mkdir -p "$APP_DIR" "$HOME/Library/LaunchAgents" "$SHARE_SYNC" "$SHARE_MOUNT"
cp "$SRC/config" "$APP_DIR/config"
cp "$SRC/guest-tools.sh" "$APP_DIR/guest-tools.sh"
chmod 600 "$APP_DIR/config"
chmod 755 "$APP_DIR/guest-tools.sh"
[ -e "$HOME/Desktop/ReimsShare" ] || ln -s "$SHARE_SYNC" "$HOME/Desktop/ReimsShare" 2>/dev/null || true

uid=$(id -u)
cf_enc="0x$(printf '%X' "$uid"):0x08000100:0x08000100"

cat >"$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.reimsgo.guest-tools</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>LANG</key>
    <string>en_US.UTF-8</string>
    <key>LC_ALL</key>
    <string>en_US.UTF-8</string>
    <key>__CF_USER_TEXT_ENCODING</key>
    <string>$cf_enc</string>
  </dict>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string>
    <string>$APP_DIR/guest-tools.sh</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>$APP_DIR/agent.log</string>
  <key>StandardErrorPath</key>
  <string>$APP_DIR/agent.log</string>
</dict>
</plist>
EOF

launchctl bootout "gui/$uid" "$PLIST" 2>/dev/null || launchctl unload "$PLIST" 2>/dev/null || true
launchctl bootstrap "gui/$uid" "$PLIST" 2>/dev/null || launchctl load -w "$PLIST"

# Verify host bridge connectivity immediately.
. "$APP_DIR/config"
if curl -fsS -m 5 -H "Authorization: Bearer $REIMS_TOKEN" "$REIMS_HOST_URL/v1/ping" >/dev/null 2>&1; then
    echo "Reims Guest Tools 4 installed and connected!"
    echo "Clipboard: UTF-8 text + PNG screenshots (two-way)"
    echo "Shared folder: ~/Desktop/ReimsShare (WebDAV live mount, auto-fallback to sync)"
    echo "Prevent-sleep: controlled live from Reims-Go host UI"
else
    echo "Reims Guest Tools 4 installed (waiting for Windows host bridge at $REIMS_HOST_URL)..."
fi
`)
}

// GuestUninstallScript cleanly removes the LaunchAgent while preserving user files.
func GuestUninstallScript() []byte {
	return []byte(`#!/bin/sh
set -e
APP_DIR="$HOME/Library/Application Support/ReimsGuestTools"
PLIST="$HOME/Library/LaunchAgents/com.reimsgo.guest-tools.plist"
SHARE_MOUNT="$HOME/ReimsShareMount"
DRIVE_MOUNT_ROOT="$HOME/ReimsWindowsDrives"
uid=$(id -u)
launchctl bootout "gui/$uid" "$PLIST" 2>/dev/null || launchctl unload "$PLIST" 2>/dev/null || true
umount "$SHARE_MOUNT" 2>/dev/null || true
for mount_point in "$DRIVE_MOUNT_ROOT"/*; do
    [ -d "$mount_point" ] || continue
    letter=${mount_point##*/}
    umount "$mount_point" 2>/dev/null || true
    link="$HOME/Desktop/Windows $letter"
    [ -L "$link" ] && rm -f "$link" 2>/dev/null || true
done
rm -f "$PLIST"
rm -rf "$APP_DIR"
echo "Reims Guest Tools uninstalled. Your ~/ReimsShare files were kept."
`)
}

// GuestPmsetScript offers an optional system-wide pmset configuration command
// for users who want persistent no-sleep settings even before login.
func GuestPmsetScript() []byte {
	return []byte(`#!/bin/sh
set -e
echo "Applying recommended macOS VM power settings (disables idle/display/disk sleep and Power Nap)..."
sudo pmset -a sleep 0 displaysleep 0 disksleep 0 powernap 0
echo "Done! Current pmset settings:"
pmset -g custom
`)
}
