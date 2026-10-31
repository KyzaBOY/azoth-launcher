package client

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Patch #6 changes one byte only (the immediate of the mov r8b), and the span it checks starts at the lea that points
// to the setting's name: an exe with anything else there is never written.
func TestChatPatchShape(t *testing.T) {
	p := ChatPatch
	if len(p.Orig) != len(p.New) {
		t.Fatalf("orig %d B, new %d B", len(p.Orig), len(p.New))
	}
	var diff []int
	for i := range p.Orig {
		if p.Orig[i] != p.New[i] {
			diff = append(diff, i)
		}
	}
	if len(diff) != 1 || diff[0] != ChatPatchImmOffset || p.Orig[ChatPatchImmOffset] != 1 || p.New[ChatPatchImmOffset] != 0 {
		t.Fatalf("different bytes %v (wanted only %d, 1 -> 0)", diff, ChatPatchImmOffset)
	}
	if !bytes.Equal(p.Orig[ChatPatchImmOffset-2:ChatPatchImmOffset], []byte{0x41, 0xB0}) {
		t.Fatalf("not mov r8b, imm8: %s", Hex(p.Orig[ChatPatchImmOffset-2:ChatPatchImmOffset+1]))
	}
	if !bytes.Equal(p.Orig[:3], []byte{0x48, 0x8D, 0x15}) {
		t.Fatalf("does not start at lea rdx, [rip+x]: %s", Hex(p.Orig[:3]))
	}
	disp := int64(int32(binary.LittleEndian.Uint32(p.Orig[3:7])))
	if got := uint64(int64(p.RVA) + 7 + disp); got != ChatPatchNameRVA {
		t.Fatalf("the lea points to RVA 0x%X, wanted 0x%X", got, ChatPatchNameRVA)
	}
}

// TestChatPatchSiteInExe checks, in the real exe (AZOTH_CLIENT_BIN = a Bin64 folder; the exe never goes into the
// repo), the span and the setting's name the lea points to.
func TestChatPatchSiteInExe(t *testing.T) {
	bin := os.Getenv("AZOTH_CLIENT_BIN")
	if bin == "" {
		t.Skip("AZOTH_CLIENT_BIN not set")
	}
	f, err := os.Open(filepath.Join(bin, ExeName))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	b := make([]byte, len(ChatPatch.Orig))
	if _, err := f.ReadAt(b, int64(ChatPatch.RVA)-0xA00); err != nil { // .text: offset = RVA - 0xA00
		t.Fatal(err)
	}
	if !bytes.Equal(b, ChatPatch.Orig) {
		t.Fatalf("the exe has %s, wanted %s", Hex(b), Hex(ChatPatch.Orig))
	}
	name := make([]byte, len(ChatPatchName)+1)
	if _, err := f.ReadAt(name, int64(ChatPatchNameRVA)-0x1800); err != nil { // .rdata: offset = RVA - 0x1800
		t.Fatal(err)
	}
	if string(name) != ChatPatchName+"\x00" {
		t.Fatalf("name at 0x%X: %q", ChatPatchNameRVA, name)
	}
}
