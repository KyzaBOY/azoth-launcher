package client

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

// applyCMSEndpoint on a scratch page standing in for .rdata: the original literal is replaced and confirmed, our value
// already there carries on, and anything else (a different build) aborts without writing a byte.
func TestApplyCMSEndpoint(t *testing.T) {
	const ours = "https://projectazoth.com/azoth-cms/v1"
	proc := windows.CurrentProcess()
	var log []string
	logf := func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }
	// base + CMSEndpointRVA == the scratch page (uintptr arithmetic wraps, as in the real call).
	seeded := func(t *testing.T, seed []byte) (base, at uintptr) {
		page := scratchPage(t)
		putBytes(t, page, seed)
		return page - uintptr(CMSEndpointRVA), page
	}

	t.Run("original is replaced", func(t *testing.T) {
		base, at := seeded(t, append([]byte(CMSEndpointOrig), 0, 'A', 'R', 'N')) // the literal, its NUL, then the next string
		if err := applyCMSEndpoint(proc, base, ours, logf); err != nil {
			t.Fatal(err)
		}
		want := append([]byte(ours), 0, 'A', 'R', 'N')
		if got := getBytes(t, at, len(want)); !bytes.Equal(got, want) {
			t.Fatalf("memory = %q, want %q", got, want)
		}
	})

	t.Run("already ours carries on", func(t *testing.T) {
		base, at := seeded(t, append([]byte(ours), 0))
		log = nil
		if err := applyCMSEndpoint(proc, base, ours, logf); err != nil {
			t.Fatal(err)
		}
		if len(log) != 1 || !bytes.Contains([]byte(log[0]), []byte("nothing to write")) {
			t.Fatalf("log = %q", log)
		}
		if got := getBytes(t, at, CMSEndpointLen+1); !bytes.Equal(got, append([]byte(ours), 0)) {
			t.Fatalf("memory changed: %q", got)
		}
	})

	t.Run("another build aborts untouched", func(t *testing.T) {
		other := append([]byte("https://example.cloudfront.net/other-xxxx"[:CMSEndpointLen]), 0)
		base, at := seeded(t, other)
		if err := applyCMSEndpoint(proc, base, ours, logf); !errors.Is(err, errUnexpectedBytes) {
			t.Fatalf("err = %v", err)
		}
		if got := getBytes(t, at, len(other)); !bytes.Equal(got, other) {
			t.Fatalf("memory changed: %q", got)
		}
	})

	t.Run("bad endpoint is refused before reading", func(t *testing.T) {
		base, _ := seeded(t, append([]byte(CMSEndpointOrig), 0))
		if err := applyCMSEndpoint(proc, base, "https://short.example", logf); err == nil {
			t.Fatal("accepted a short endpoint")
		}
	})
}
