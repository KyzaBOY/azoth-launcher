package client

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// scratchPage is a page of this very process, standing in for the .text of the game: applyCodePatch reads, protects
// and writes it with the same calls it uses on the suspended game.
func scratchPage(t *testing.T) uintptr {
	t.Helper()
	page, err := windows.VirtualAlloc(0, 4096, windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.VirtualFree(page, 0, windows.MEM_RELEASE) })
	return page
}

func putBytes(t *testing.T, addr uintptr, b []byte) {
	t.Helper()
	var n uintptr
	if err := windows.WriteProcessMemory(windows.CurrentProcess(), addr, &b[0], uintptr(len(b)), &n); err != nil || n != uintptr(len(b)) {
		t.Fatalf("seed: %v (%d of %d bytes)", err, n, len(b))
	}
}

func getBytes(t *testing.T, addr uintptr, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if err := readMem(windows.CurrentProcess(), addr, b); err != nil {
		t.Fatal(err)
	}
	return b
}

// applyCodePatch with the chat patch: the original span is written and read back, the span already patched is left
// alone, and anything else (a different build) aborts without writing a single byte.
func TestApplyCodePatchChat(t *testing.T) {
	const at = 0x40 // where the span sits inside the page; the "base" of the call is the page itself
	patch := CodePatch{RVA: at, Orig: ChatPatch.Orig, New: ChatPatch.New}
	proc := windows.CurrentProcess()
	var log []string
	logf := func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }

	t.Run("original is written and confirmed", func(t *testing.T) {
		page := scratchPage(t)
		putBytes(t, page+at, patch.Orig)
		log = nil
		written, err := applyCodePatch(proc, page, "chat", patch, logf)
		if err != nil || !written {
			t.Fatalf("written=%v err=%v", written, err)
		}
		if got := getBytes(t, page+at, len(patch.New)); !bytes.Equal(got, patch.New) {
			t.Fatalf("memory has %s, wanted %s", Hex(got), Hex(patch.New))
		}
		if !strings.Contains(strings.Join(log, "\n"), "[chat] re-read confirmed") {
			t.Fatalf("no confirmation in the log: %q", log)
		}
	})

	t.Run("already patched is left alone", func(t *testing.T) {
		page := scratchPage(t)
		putBytes(t, page+at, patch.New)
		log = nil
		written, err := applyCodePatch(proc, page, "chat", patch, logf)
		if err != nil || written {
			t.Fatalf("written=%v err=%v", written, err)
		}
		if got := getBytes(t, page+at, len(patch.New)); !bytes.Equal(got, patch.New) {
			t.Fatalf("memory has %s", Hex(got))
		}
		if !strings.Contains(strings.Join(log, "\n"), "already patched") {
			t.Fatalf("no 'already patched' in the log: %q", log)
		}
	})

	// Every one of the 29 bytes is checked: a single different byte anywhere in the span aborts, and the span stays
	// exactly as it was (the immediate included).
	t.Run("any other span aborts without writing", func(t *testing.T) {
		for i := range patch.Orig {
			page := scratchPage(t)
			other := append([]byte(nil), patch.Orig...)
			other[i] ^= 0x5A
			putBytes(t, page+at, other)
			written, err := applyCodePatch(proc, page, "chat", patch, logf)
			if written || !errors.Is(err, errUnexpectedBytes) {
				t.Fatalf("byte %d changed: written=%v err=%v", i, written, err)
			}
			if got := getBytes(t, page+at, len(other)); !bytes.Equal(got, other) {
				t.Fatalf("byte %d changed: the span was touched: %s", i, Hex(got))
			}
		}
	})

	t.Run("immediate with another value aborts", func(t *testing.T) {
		page := scratchPage(t)
		other := append([]byte(nil), patch.Orig...)
		other[ChatPatchImmOffset] = 0x02
		putBytes(t, page+at, other)
		if written, err := applyCodePatch(proc, page, "chat", patch, logf); written || !errors.Is(err, errUnexpectedBytes) {
			t.Fatalf("written=%v err=%v", written, err)
		}
	})

	t.Run("bad definition", func(t *testing.T) {
		page := scratchPage(t)
		for _, bad := range []CodePatch{{RVA: at}, {RVA: at, Orig: patch.Orig, New: patch.New[:3]}} {
			if _, err := applyCodePatch(proc, page, "chat", bad, logf); err == nil {
				t.Fatalf("accepted %+v", bad)
			}
		}
	})
}

// TestLaunchSelfTestRealExe runs the real client.Launch against the real NewWorld.exe (AZOTH_CLIENT_BIN = an isolated
// Bin64, never the Steam install) in self-test mode: the process is created suspended, every patch is applied and
// read back, and the process is terminated before it runs an instruction. It never changes a file.
func TestLaunchSelfTestRealExe(t *testing.T) {
	bin := os.Getenv("AZOTH_CLIENT_BIN")
	if bin == "" {
		t.Skip("AZOTH_CLIENT_BIN not set")
	}
	var log []string
	res, err := Launch(LaunchOptions{
		BinDir:      bin,
		GatewayAddr: "127.0.0.1:5999",
		PingHost:    "127.0.0.1",
		Persona:     "selftest",
		RegionName:  "Azoth Bug Hunting", // o build dos Bug Hunters leva os dois patches (chat + nome da região)
		CMSEndpoint: "https://projectazoth.com/azoth-cms/v1", // patch #7: a notícia do menu vem do nosso servidor
		SelfTest:    true,
		Log:        func(s string) { log = append(log, s); t.Log(s) },
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if !res.ChatPatched {
		t.Fatalf("ChatPatched = false (res %+v)", res)
	}
	if res.RegionName != "Azoth Bug Hunting" {
		t.Fatalf("RegionName = %q, queria o do build (res %+v)", res.RegionName, res)
	}
	if res.CMSEndpoint != "https://projectazoth.com/azoth-cms/v1" {
		t.Fatalf("CMSEndpoint = %q (res %+v)", res.CMSEndpoint, res)
	}
	all := strings.Join(log, "\n")
	orig, patched := Hex(ChatPatch.Orig), Hex(ChatPatch.New)
	if !strings.Contains(all, "[chat] code at base+0x616D97F") {
		t.Fatalf("no 'code at' line for the chat patch:\n%s", all)
	}
	if res.ChatPatchedInMem {
		if !strings.Contains(all, orig) {
			t.Fatalf("the original span was not logged:\n%s", all)
		}
		if !strings.Contains(all, "[chat] re-read confirmed: "+patched) {
			t.Fatalf("no confirmation with the patched span:\n%s", all)
		}
	} else if !strings.Contains(all, "[chat] already patched") {
		t.Fatalf("not written and not 'already patched':\n%s", all)
	}
	if !strings.Contains(all, "self-test: process") {
		t.Fatalf("the self-test did not terminate the process:\n%s", all)
	}
}
