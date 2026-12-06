package artifact

import (
	"archive/zip"
	"fmt"
	"regexp"
	"strconv"
)

const (
	pageAlignmentUnspecified = 0
	pageAlignment16K         = 2
	pageAlignment64K         = 3
)

type bundleConfig struct {
	version           string
	uncompressSet     bool
	uncompress        bool
	pageAlignmentEnum uint64
}

func parseBundleConfig(b []byte) (bundleConfig, error) {
	var c bundleConfig
	err := eachField(b, func(num, wire int, data []byte, _ uint64) error {
		if wire != wireBytes {
			return nil
		}
		switch num {
		case 1:
			return eachField(data, func(num, wire int, data []byte, _ uint64) error {
				if num == 2 && wire == wireBytes {
					c.version = string(data)
				}
				return nil
			})
		case 2:
			return eachField(data, func(num, wire int, data []byte, _ uint64) error {
				if num != 2 || wire != wireBytes {
					return nil
				}
				c.uncompressSet = true
				return eachField(data, func(num, wire int, _ []byte, v uint64) error {
					if wire != wireVarint {
						return nil
					}
					switch num {
					case 1:
						c.uncompress = v != 0
					case 2:
						c.pageAlignmentEnum = v
					}
					return nil
				})
			})
		}
		return nil
	})
	return c, err
}

type bundletoolVersion struct {
	parts     [3]int
	qualified bool
}

var bundletoolVersionRE = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(-.+)?$`)

func parseBundletoolVersion(s string) (bundletoolVersion, error) {
	m := bundletoolVersionRE.FindStringSubmatch(s)
	if m == nil {
		return bundletoolVersion{}, fmt.Errorf("bundletool version %q is not <major>.<minor>.<revision>[-<qualifier>]", s)
	}
	var v bundletoolVersion
	for i := range v.parts {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return bundletoolVersion{}, fmt.Errorf("bundletool version %q: %w", s, err)
		}
		v.parts[i] = n
	}
	v.qualified = m[4] != ""
	return v, nil
}

func (v bundletoolVersion) atLeast(major, minor, revision int) bool {
	want := [3]int{major, minor, revision}
	for i := range v.parts {
		if v.parts[i] != want[i] {
			return v.parts[i] > want[i]
		}
	}
	return !v.qualified
}

func (c bundleConfig) uncompressedLibAlign() (uint64, error) {
	current := c.version == ""
	var v bundletoolVersion
	if !current {
		var err error
		if v, err = parseBundletoolVersion(c.version); err != nil {
			return 0, err
		}
	}
	uncompress := current || v.atLeast(0, 6, 0)
	if c.uncompressSet {
		uncompress = c.uncompress
	}
	if !uncompress {
		return 0, nil
	}
	switch c.pageAlignmentEnum {
	case pageAlignmentUnspecified:
		if current || v.atLeast(1, 17, 0) {
			return pageSize16KB, nil
		}
		return 4 << 10, nil
	case pageAlignment16K:
		return pageSize16KB, nil
	case pageAlignment64K:
		return 64 << 10, nil
	default:
		return 4 << 10, nil
	}
}

type BundleLibPacking struct {
	Bundletool        string
	UncompressedAlign uint64
	Unread            string
}

func bundleLibPacking(f *zip.File, budget *int64) BundleLibPacking {
	raw, err := readEntry(f, budget)
	if err != nil {
		return BundleLibPacking{Unread: err.Error()}
	}
	c, err := parseBundleConfig(raw)
	if err != nil {
		return BundleLibPacking{Unread: err.Error()}
	}
	align, err := c.uncompressedLibAlign()
	if err != nil {
		return BundleLibPacking{Unread: err.Error()}
	}
	return BundleLibPacking{Bundletool: c.version, UncompressedAlign: align}
}
