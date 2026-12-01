package reims

import (
	"regexp"
	"strings"
)

var (
	reLogMac     = regexp.MustCompile(`(?i)\b(mac[\s:=]+)["']?[0-9a-f]{2}(?::[0-9a-f]{2}){5}["']?`)
	reLogSerial  = regexp.MustCompile(`(?i)\b(serial[\s:=]+)["']?[A-Z0-9]{8,}["']?`)
	reLogECID    = regexp.MustCompile(`(?i)\b(ecid[\s:=]+)["']?(?:0x[0-9a-f]+|\d{6,})["']?`)
	reLogOSK     = regexp.MustCompile(`(?i)\b(osk=)[^\s,"']+`)
	reLogBearer  = regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._~+/-]{16,}`)
	reLogTokenKV = regexp.MustCompile(`(?i)((?:REIMS_TOKEN|"token")\s*[:=]\s*["']?)[A-Za-z0-9._~+/-]{16,}(["']?)`)
)

// RedactLogLine removes MAC addresses, SMBIOS serial numbers, Apple ECIDs, SMC OSK keys, and
// Guest Tools Bearer tokens before lines are emitted or exported.
func RedactLogLine(line string) string {
	line = reLogMac.ReplaceAllString(line, "${1}[redacted]")
	line = reLogSerial.ReplaceAllString(line, "${1}[redacted]")
	line = reLogECID.ReplaceAllString(line, "${1}[redacted]")
	line = reLogOSK.ReplaceAllString(line, "${1}[redacted]")
	line = reLogBearer.ReplaceAllString(line, "${1}[redacted]")
	line = reLogTokenKV.ReplaceAllString(line, "${1}[redacted]${2}")
	return line
}

// RedactText applies RedactLogLine across a multi-line log or JSON text block.
func RedactText(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = RedactLogLine(l)
	}
	return strings.Join(lines, "\n")
}
