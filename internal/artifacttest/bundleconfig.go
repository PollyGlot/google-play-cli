package artifacttest

import "encoding/binary"

type BundleConfig struct {
	Bundletool    string
	Uncompress    bool
	UncompressSet bool
	Alignment     uint64
}

func BundleConfigOf(c BundleConfig) []byte {
	var out []byte
	if c.Bundletool != "" {
		out = field(1, field(2, []byte(c.Bundletool)))
	}
	if !c.UncompressSet {
		return out
	}
	var uncompress []byte
	if c.Uncompress {
		uncompress = varintField(1, 1)
	}
	if c.Alignment != 0 {
		uncompress = append(uncompress, varintField(2, c.Alignment)...)
	}
	return append(out, field(2, field(2, uncompress))...)
}

func varintField(num int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(num)<<3), v)
}
