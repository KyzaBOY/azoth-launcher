package client

import (
	"bytes"
	"fmt"

	"golang.org/x/sys/windows"
)

// applyCMSEndpoint overwrites the omni.cms.endpoint default. The original value
// is replaced, our value already there carries on, anything else aborts before
// writing (a different build).
func applyCMSEndpoint(proc windows.Handle, base uintptr, endpoint string, logf func(string, ...any)) error {
	want, err := cmsValue(endpoint)
	if err != nil {
		return fmt.Errorf("[cms] %w", err)
	}
	addr := base + uintptr(CMSEndpointRVA)
	cur := make([]byte, CMSEndpointLen+1) // the literal and its NUL
	if err := readMem(proc, addr, cur); err != nil {
		return fmt.Errorf("[cms] read endpoint at 0x%X: %w", addr, err)
	}
	switch {
	case bytes.Equal(cur, append(append([]byte{}, want...), 0)):
		logf("[cms] endpoint already %q: nothing to write", endpoint)
		return nil
	case !bytes.Equal(cur, append([]byte(CMSEndpointOrig), 0)):
		return fmt.Errorf("[cms] %w: endpoint = %q (expected %q)", errUnexpectedBytes, cur, CMSEndpointOrig)
	}
	if err := writeMem(proc, addr, want, windows.PAGE_READWRITE, false); err != nil {
		return fmt.Errorf("[cms] in-memory patch: %w", err)
	}
	after := make([]byte, len(want)+1)
	if err := readMem(proc, addr, after); err != nil {
		return fmt.Errorf("[cms] re-read endpoint: %w", err)
	}
	if !bytes.Equal(after[:len(want)], want) || after[len(want)] != 0 {
		return fmt.Errorf("[cms] %w: endpoint = %q", errPatchNotConfirmed, after)
	}
	logf("[cms] endpoint %s -> %s (relative CMS paths and images now come from our server)", CMSEndpointOrig, endpoint)
	return nil
}
