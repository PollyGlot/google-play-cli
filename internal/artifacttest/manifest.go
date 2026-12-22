package artifacttest

import (
	"bytes"
	"strconv"
	"testing"
)

type Manifest struct {
	Package     string
	VersionCode int
	TargetSDK   int
	Features    []Feature
}

type Feature struct {
	Name     string
	Optional bool
}

const DefaultTargetSDK = 1000

const androidNS = "http://schemas.android.com/apk/res/android"

func AABManifest(t *testing.T, dir, name string, m Manifest) string {
	t.Helper()
	return Zip(t, dir, name, map[string][]byte{
		"BundleConfig.pb":                   {},
		"base/manifest/AndroidManifest.xml": ProtoManifestOf(m),
	})
}

func APKManifest(t *testing.T, dir, name string, m Manifest) string {
	t.Helper()
	return Zip(t, dir, name, map[string][]byte{
		"AndroidManifest.xml": BinaryXMLManifestOf(m),
	})
}

func ProtoManifestOf(m Manifest) []byte {
	var children []byte
	if m.TargetSDK > 0 {
		children = append(children, field(5, field(1, protoElement("uses-sdk",
			protoAttr(androidNS, "targetSdkVersion", strconv.Itoa(m.TargetSDK)))))...)
	}
	for _, f := range m.Features {
		attrs := [][]byte{protoAttr(androidNS, "name", f.Name)}
		if f.Optional {
			attrs = append(attrs, protoAttr(androidNS, "required", "false"))
		}
		children = append(children, field(5, field(1, protoElement("uses-feature", attrs...)))...)
	}
	attrs := [][]byte{protoAttr("", "package", m.Package)}
	if m.VersionCode > 0 {
		attrs = append(attrs, protoAttr(androidNS, "versionCode", strconv.Itoa(m.VersionCode)))
	}
	return field(1, concat(protoElement("manifest", attrs...), children))
}

func protoElement(name string, attrs ...[]byte) []byte {
	out := field(3, []byte(name))
	for _, a := range attrs {
		out = append(out, field(4, a)...)
	}
	return out
}

func protoAttr(ns, name, value string) []byte {
	var out []byte
	if ns != "" {
		out = field(1, []byte(ns))
	}
	return concat(out, field(2, []byte(name)), field(3, []byte(value)))
}

const (
	endElemChunkType = 0x0103
	resTypeIntDec    = 0x10
	resTypeBoolean   = 0x12
)

type xmlAttrSpec struct {
	ns, name string
	raw      string
	dataType byte
	data     uint32
}

type xmlBuilder struct {
	strs  []string
	index map[string]uint32
	elems bytes.Buffer
}

func (b *xmlBuilder) idx(s string) uint32 {
	if i, ok := b.index[s]; ok {
		return i
	}
	i := uint32(len(b.strs))
	b.index[s] = i
	b.strs = append(b.strs, s)
	return i
}

func (b *xmlBuilder) start(name string, attrs ...xmlAttrSpec) {
	out := &b.elems
	writeU16(out, startElemChunkType)
	writeU16(out, 16)
	writeU32(out, uint32(16+20+20*len(attrs)))
	writeU32(out, 1)
	writeU32(out, noEntry)
	writeU32(out, noEntry)
	writeU32(out, b.idx(name))
	writeU16(out, 20)
	writeU16(out, 20)
	writeU16(out, uint16(len(attrs)))
	writeU16(out, 0)
	writeU16(out, 0)
	writeU16(out, 0)
	for _, a := range attrs {
		ns := uint32(noEntry)
		if a.ns != "" {
			ns = b.idx(a.ns)
		}
		raw, data := uint32(noEntry), a.data
		if a.dataType == resTypeString {
			raw = b.idx(a.raw)
			data = raw
		}
		writeU32(out, ns)
		writeU32(out, b.idx(a.name))
		writeU32(out, raw)
		writeU16(out, 8)
		out.WriteByte(0)
		out.WriteByte(a.dataType)
		writeU32(out, data)
	}
}

func (b *xmlBuilder) end(name string) {
	out := &b.elems
	writeU16(out, endElemChunkType)
	writeU16(out, 16)
	writeU32(out, 24)
	writeU32(out, 1)
	writeU32(out, noEntry)
	writeU32(out, noEntry)
	writeU32(out, b.idx(name))
}

func BinaryXMLManifestOf(m Manifest) []byte {
	b := &xmlBuilder{index: map[string]uint32{}}
	attrs := []xmlAttrSpec{{name: "package", raw: m.Package, dataType: resTypeString}}
	if m.VersionCode > 0 {
		attrs = append(attrs, xmlAttrSpec{ns: androidNS, name: "versionCode", dataType: resTypeIntDec, data: uint32(m.VersionCode)})
	}
	b.start("manifest", attrs...)
	if m.TargetSDK > 0 {
		b.start("uses-sdk", xmlAttrSpec{ns: androidNS, name: "targetSdkVersion", dataType: resTypeIntDec, data: uint32(m.TargetSDK)})
		b.end("uses-sdk")
	}
	for _, f := range m.Features {
		required := uint32(noEntry)
		if f.Optional {
			required = 0
		}
		b.start("uses-feature",
			xmlAttrSpec{ns: androidNS, name: "name", raw: f.Name, dataType: resTypeString},
			xmlAttrSpec{ns: androidNS, name: "required", dataType: resTypeBoolean, data: required})
		b.end("uses-feature")
	}
	b.end("manifest")

	pool := stringPool(b.strs, false, 0)
	var out bytes.Buffer
	writeU16(&out, xmlChunkType)
	writeU16(&out, 8)
	writeU32(&out, uint32(8+len(pool)+b.elems.Len()))
	out.Write(pool)
	out.Write(b.elems.Bytes())
	return out.Bytes()
}
