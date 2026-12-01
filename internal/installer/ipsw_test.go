package installer

import (
	"testing"
)

func TestParseIPSWList(t *testing.T) {
	sample := "" +
		"Apple offers macOS 27.2.1 (26B131): https://updates.cdn-apple.com/2026/UniversalMac_27.2.1_26B131_Restore.ipsw\n" +
		"Downloaded, in D:\\reims\\installers:\n" +
		"  macOS 27.2.1 (26B131)  16.5 GB  UniversalMac_27.2.1_26B131_Restore.ipsw\n" +
		"  macOS 26.7.3 (25G342)  15.2 GB  UniversalMac_26.7.3_25G342_Restore.ipsw\n"

	list, urls := ParseIPSWList(sample)
	if len(list) != 2 {
		t.Fatalf("len(list) = %d, want 2 (%+v)", len(list), list)
	}
	if list[0].Version != "27.2.1" || list[0].Build != "26B131" || list[0].Size != int64(16.5*1e9) {
		t.Errorf("list[0] = %+v", list[0])
	}
	if urls["27.2.1|26B131"] != "https://updates.cdn-apple.com/2026/UniversalMac_27.2.1_26B131_Restore.ipsw" {
		t.Errorf("url = %q", urls["27.2.1|26B131"])
	}
	if list[1].Version != "26.7.3" || list[1].Build != "25G342" || list[1].Size != int64(15.2*1e9) {
		t.Errorf("list[1] = %+v", list[1])
	}
}

func TestParseRestoreProgressLine(t *testing.T) {
	u, ok := ParseRestoreProgressLine("  42% of 16.5 GB")
	if !ok || u.Kind != KindProgress || u.Percent != 42 || u.Total != int64(16.5*1e9) {
		t.Fatalf("progress = %+v, ok=%v", u, ok)
	}
	u, ok = ParseRestoreProgressLine("Downloading UniversalMac_27.2.1_26B131_Restore.ipsw")
	if !ok || u.Kind != KindStep || u.Message != "Downloading UniversalMac_27.2.1_26B131_Restore.ipsw" {
		t.Fatalf("step = %+v, ok=%v", u, ok)
	}
	u, ok = ParseRestoreProgressLine("  verifying SHA-1")
	if !ok || u.Kind != KindNote || u.Message != "verifying SHA-1" {
		t.Fatalf("note = %+v, ok=%v", u, ok)
	}
	if _, ok := ParseRestoreProgressLine("   "); ok {
		t.Fatal("blank line should be ignored")
	}
}
