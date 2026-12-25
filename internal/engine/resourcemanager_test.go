package engine

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writeTinyWZL(t *testing.T, dir, base string) {
	t.Helper()
	var wzl bytes.Buffer
	hdr := make([]byte, 64)
	copy(hdr, "www.shandagames.com")
	binary.LittleEndian.PutUint32(hdr[44:48], 1)
	wzl.Write(hdr)

	off := int32(wzl.Len())
	var comp bytes.Buffer
	zw := zlib.NewWriter(&comp)
	_, _ = zw.Write([]byte{1, 1, 1, 1})
	_ = zw.Close()

	var info [16]byte
	info[0] = 3
	binary.LittleEndian.PutUint16(info[4:6], 2)
	binary.LittleEndian.PutUint16(info[6:8], 2)
	binary.LittleEndian.PutUint32(info[12:16], uint32(comp.Len()))
	wzl.Write(info[:])
	wzl.Write(comp.Bytes())

	var wzx bytes.Buffer
	xhdr := make([]byte, 48)
	binary.LittleEndian.PutUint32(xhdr[44:48], 1)
	wzx.Write(xhdr)
	_ = binary.Write(&wzx, binary.LittleEndian, off)

	if err := os.WriteFile(filepath.Join(dir, base+".wzl"), wzl.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, base+".wzx"), wzx.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResourceManagerExtendedMapLibs(t *testing.T) {
	dir := t.TempDir()
	writeTinyWZL(t, dir, "Tiles8")
	writeTinyWZL(t, dir, "SmTiles2")
	writeTinyWZL(t, dir, "Objects30")

	rm := &ResourceManager{dataDir: dir}
	defer rm.closeAllWils()

	if f := rm.GetTilesFile(7); f == nil || f.Count != 1 {
		t.Fatalf("GetTilesFile(7) = %v, want Tiles8.wzl with 1 image", f)
	}
	if f := rm.GetSmTilesFile(1); f == nil || f.Count != 1 {
		t.Fatalf("GetSmTilesFile(1) = %v, want SmTiles2.wzl with 1 image", f)
	}
	if f := rm.GetObjectsFile(29); f == nil || f.Count != 1 {
		t.Fatalf("GetObjectsFile(29) = %v, want Objects30.wzl with 1 image", f)
	}
	if f := rm.GetTilesFile(99); f != nil {
		t.Fatalf("missing Tiles100 should return nil, got %v", f)
	}
}
