package artifacttest

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"debug/elf"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func SharedLib(class elf.Class, aligns ...uint64) []byte {
	var out bytes.Buffer
	ident := [elf.EI_NIDENT]byte{0x7f, 'E', 'L', 'F', byte(class), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)}
	if class == elf.ELFCLASS32 {
		hdr := elf.Header32{Ident: ident, Type: uint16(elf.ET_DYN), Machine: uint16(elf.EM_ARM), Version: uint32(elf.EV_CURRENT),
			Phoff: uint32(binary.Size(elf.Header32{})), Ehsize: uint16(binary.Size(elf.Header32{})),
			Phentsize: uint16(binary.Size(elf.Prog32{})), Phnum: uint16(len(aligns))}
		_ = binary.Write(&out, binary.LittleEndian, hdr)
		for _, a := range aligns {
			_ = binary.Write(&out, binary.LittleEndian, elf.Prog32{Type: uint32(elf.PT_LOAD), Align: uint32(a)})
		}
		return out.Bytes()
	}
	hdr := elf.Header64{Ident: ident, Type: uint16(elf.ET_DYN), Machine: uint16(elf.EM_AARCH64), Version: uint32(elf.EV_CURRENT),
		Phoff: uint64(binary.Size(elf.Header64{})), Ehsize: uint16(binary.Size(elf.Header64{})),
		Phentsize: uint16(binary.Size(elf.Prog64{})), Phnum: uint16(len(aligns) + 1)}
	_ = binary.Write(&out, binary.LittleEndian, hdr)
	_ = binary.Write(&out, binary.LittleEndian, elf.Prog64{Type: uint32(elf.PT_GNU_STACK), Align: 1})
	for _, a := range aligns {
		_ = binary.Write(&out, binary.LittleEndian, elf.Prog64{Type: uint32(elf.PT_LOAD), Align: a})
	}
	return out.Bytes()
}

type Member struct {
	Name   string
	Data   []byte
	Stored bool
	Align  int
}

func OrderedZip(t *testing.T, dir, name string, members []Member) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range members {
		raw := m.Data
		hdr := &zip.FileHeader{Name: m.Name, Method: zip.Store, CRC32: crc32.ChecksumIEEE(m.Data), UncompressedSize64: uint64(len(m.Data))}
		if !m.Stored {
			hdr.Method = zip.Deflate
			var c bytes.Buffer
			fw, _ := flate.NewWriter(&c, flate.DefaultCompression)
			_, _ = fw.Write(m.Data)
			_ = fw.Close()
			raw = c.Bytes()
		}
		hdr.CompressedSize64 = uint64(len(raw))
		if m.Align > 0 {
			if err := zw.Flush(); err != nil {
				t.Fatalf("zip flush: %v", err)
			}
			const localHeader, extraHeader = 30, 4
			at := buf.Len() + localHeader + len(m.Name) + extraHeader
			pad := (m.Align - at%m.Align) % m.Align
			hdr.Extra = binary.LittleEndian.AppendUint16(nil, 0xd935)
			hdr.Extra = binary.LittleEndian.AppendUint16(hdr.Extra, uint16(pad))
			hdr.Extra = append(hdr.Extra, make([]byte, pad)...)
		}
		w, err := zw.CreateRaw(hdr)
		if err != nil {
			t.Fatalf("zip.CreateRaw(%q): %v", m.Name, err)
		}
		if _, err := w.Write(raw); err != nil {
			t.Fatalf("write %q: %v", m.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip reopen: %v", err)
	}
	for i, f := range zr.File {
		if off, err := f.DataOffset(); err != nil || (members[i].Align > 0 && off%int64(members[i].Align) != 0) {
			t.Fatalf("%s: data offset %d (%v), want a multiple of %d", f.Name, off, err, members[i].Align)
		}
	}
	return WriteFile(t, dir, name, buf.Bytes())
}
