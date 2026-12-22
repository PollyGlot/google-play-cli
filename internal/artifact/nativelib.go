package artifact

import (
	"archive/zip"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

const (
	pageSize16KB         = 16 << 10
	pageSizeMinTargetSDK = 35
	pageSizeDeadline     = "2027-02-01"
	maxELFHeaderBytes    = 8 << 10
)

var pageSizeABIs = []string{"arm64-v8a", "x86_64"}

type NativeLib struct {
	Path      string
	ABI       string
	LoadAlign uint64
	Stored    bool
	ZipOffset int64
	Unread    string
}

func nativeLibABI(kind Kind, name string) (string, bool) {
	parts := strings.Split(name, "/")
	if kind == KindBundle {
		if len(parts) != 4 {
			return "", false
		}
		parts = parts[1:]
	}
	if len(parts) != 3 || parts[0] != "lib" || !strings.HasSuffix(parts[2], ".so") || !slices.Contains(pageSizeABIs, parts[1]) {
		return "", false
	}
	return parts[1], true
}

func nativeLibs(kind Kind, files []*zip.File, budget *int64) []NativeLib {
	var out []NativeLib
	for _, f := range files {
		abi, ok := nativeLibABI(kind, f.Name)
		if !ok {
			continue
		}
		lib := NativeLib{Path: f.Name, ABI: abi}
		if kind == KindAPK && f.Method == zip.Store {
			if off, err := f.DataOffset(); err == nil {
				lib.Stored, lib.ZipOffset = true, off
			}
		}
		prefix, err := readPrefix(f, maxELFHeaderBytes, budget)
		if err == nil {
			lib.LoadAlign, err = minLoadAlign(prefix)
		}
		if err != nil {
			lib.Unread = err.Error()
		}
		out = append(out, lib)
	}
	return out
}

func readPrefix(f *zip.File, n int64, budget *int64) ([]byte, error) {
	n = min(n, *budget)
	if n <= 0 {
		return nil, fmt.Errorf("preflight decompression budget of %d bytes is exhausted", maxTotalDecompressedBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, n))
	*budget -= int64(len(b))
	return b, err
}

func minLoadAlign(b []byte) (uint64, error) {
	if len(b) < elf.EI_NIDENT || string(b[:4]) != elf.ELFMAG {
		return 0, errors.New("not an ELF file")
	}
	if elf.Class(b[elf.EI_CLASS]) != elf.ELFCLASS64 {
		return 0, errors.New("not a 64-bit ELF file")
	}
	var bo binary.ByteOrder
	switch elf.Data(b[elf.EI_DATA]) {
	case elf.ELFDATA2LSB:
		bo = binary.LittleEndian
	case elf.ELFDATA2MSB:
		bo = binary.BigEndian
	default:
		return 0, errors.New("unknown ELF byte order")
	}
	var hdr elf.Header64
	if _, err := binary.Decode(b, bo, &hdr); err != nil {
		return 0, errors.New("truncated ELF header")
	}
	progSize := uint64(binary.Size(elf.Prog64{}))
	if uint64(hdr.Phentsize) != progSize {
		return 0, fmt.Errorf("program header entry size %d, want %d", hdr.Phentsize, progSize)
	}
	if hdr.Phoff > uint64(len(b)) || hdr.Phoff+uint64(hdr.Phnum)*progSize > uint64(len(b)) {
		return 0, fmt.Errorf("program headers lie past the first %d bytes", len(b))
	}
	var (
		align uint64
		found bool
	)
	for i := range uint64(hdr.Phnum) {
		var p elf.Prog64
		if _, err := binary.Decode(b[hdr.Phoff+i*progSize:], bo, &p); err != nil {
			return 0, errors.New("truncated program header")
		}
		if elf.ProgType(p.Type) == elf.PT_LOAD && (!found || p.Align < align) {
			align, found = p.Align, true
		}
	}
	if !found {
		return 0, errors.New("no PT_LOAD segment")
	}
	return align, nil
}

func pageSizeApplies(info Info) bool {
	return info.TargetSDK >= pageSizeMinTargetSDK
}

func checkPageSize(info Info, _ time.Time) []Finding {
	if !pageSizeApplies(info) {
		return nil
	}
	var out []Finding
	if p := info.BundleLibs; p.UncompressedAlign != 0 && p.UncompressedAlign < pageSize16KB && len(info.NativeLibs) > 0 {
		built := "no bundletool version recorded"
		if p.Bundletool != "" {
			built = "built by bundletool " + p.Bundletool
		}
		out = append(out, Finding{
			Code: exit.CodeNativeLibNot16KBAligned,
			Message: fmt.Sprintf("%s (%s) has Google Play store native libraries uncompressed at %d-byte zip alignment in the APKs Google Play generates, so the bundle's 64-bit native libraries (%d) do not support 16 KB memory pages, which Google Play requires of updates targeting API level %d or higher from %s (build with AGP 8.5.1 or higher, or compress them with useLegacyPackaging)",
				aabBundleConfigPath, built, p.UncompressedAlign, len(info.NativeLibs), pageSizeMinTargetSDK, pageSizeDeadline),
		})
	}
	for _, lib := range info.NativeLibs {
		var why []string
		if lib.Unread == "" && lib.LoadAlign < pageSize16KB {
			why = append(why, fmt.Sprintf("a PT_LOAD segment is aligned to %d bytes", lib.LoadAlign))
		}
		if lib.Stored && lib.ZipOffset%pageSize16KB != 0 {
			why = append(why, fmt.Sprintf("it is stored uncompressed at zip offset %d, off a 16 KB boundary", lib.ZipOffset))
		}
		if len(why) == 0 {
			continue
		}
		out = append(out, Finding{
			Code: exit.CodeNativeLibNot16KBAligned,
			Message: fmt.Sprintf("native library %s (%s) does not support 16 KB memory pages (%s), which Google Play requires of updates targeting API level %d or higher from %s",
				lib.Path, lib.ABI, strings.Join(why, "; "), pageSizeMinTargetSDK, pageSizeDeadline),
		})
	}
	return out
}
