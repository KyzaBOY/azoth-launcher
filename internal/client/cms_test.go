package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCMSValue(t *testing.T) {
	good := "https://projectazoth.com/azoth-cms/v1"
	b, err := cmsValue(good)
	if err != nil || string(b) != good {
		t.Fatalf("good endpoint: %q %v", b, err)
	}
	for name, bad := range map[string]string{
		"empty":          "",
		"too short":      "https://projectazoth.com",
		"too long":       good + "x",
		"not https":      "http://projectazoth.com/azoth-cms/v1x",
		"no scheme":      strings.Repeat("h", CMSEndpointLen),
		"space":          "https://projectazoth.com/azoth cms/v",
		"non-ASCII":      "https://projectazoth.com/azoth-cms/vé",
		"control byte":   "https://projectazoth.com/azoth-cms/v\x1f",
		"DEL":            "https://projectazoth.com/azoth-cms/\x7f1",
		"NUL":            "https://projectazoth.com/azoth-cms/v\x00",
		"trailing slash": "https://projectazoth.com/azoth-cms/v/",
	} {
		if _, err := cmsValue(bad); err == nil {
			t.Errorf("%s: %q accepted", name, bad)
		}
	}
}

// TestCMSEndpointInExe checks the original literal (and its NUL) in the real exe
// when AZOTH_CLIENT_BIN points at a Bin64 folder (the exe never goes in the repo).
func TestCMSEndpointInExe(t *testing.T) {
	bin := os.Getenv("AZOTH_CLIENT_BIN")
	if bin == "" {
		t.Skip("AZOTH_CLIENT_BIN not set")
	}
	f, err := os.Open(filepath.Join(bin, ExeName))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	b := make([]byte, CMSEndpointLen+1)
	if _, err := f.ReadAt(b, int64(CMSEndpointRVA)-0x1800); err != nil { // .rdata: offset = RVA - 0x1800
		t.Fatal(err)
	}
	if string(b) != CMSEndpointOrig+"\x00" {
		t.Fatalf("exe has %q, want %q + NUL", b, CMSEndpointOrig)
	}
}
