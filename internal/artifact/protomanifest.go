package artifact

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	wireVarint = 0
	wire64     = 1
	wireBytes  = 2
	wire32     = 5
)

var errBadWire = errors.New("malformed protobuf")

func parseProtoManifest(b []byte) (manifest, error) {
	var root []byte
	if err := eachField(b, func(num int, wire int, data []byte, _ uint64) error {
		if num == 1 && wire == wireBytes {
			root = data
		}
		return nil
	}); err != nil {
		return manifest{}, err
	}
	if root == nil {
		return manifest{}, errors.New("root XmlNode carries no element")
	}

	element, err := parseProtoElement(root)
	if err != nil {
		return manifest{}, err
	}
	if element.name != "manifest" {
		return manifest{}, fmt.Errorf("root element is %q, not <manifest>", element.name)
	}

	var m manifest
	for _, a := range element.attrs {
		if a.ns == "" && a.name == "package" {
			if a.value == "" {
				return manifest{}, errors.New("<manifest> package attribute is empty")
			}
			m.pkg = a.value
			break
		}
	}
	if m.pkg == "" {
		return manifest{}, errors.New("<manifest> declares no package attribute")
	}

	m.versionCode = versionCodeOf(element.attrs)

	return withProtoChildren(m, element.children), nil
}

func withProtoChildren(m manifest, children [][]byte) manifest {
	for _, node := range children {
		var child []byte
		if err := eachField(node, func(num int, wire int, data []byte, _ uint64) error {
			if num == 1 && wire == wireBytes {
				child = data
			}
			return nil
		}); err != nil {
			return m.headOnly()
		}
		if child == nil {
			continue
		}
		e, err := parseProtoElement(child)
		if err != nil {
			return m.headOnly()
		}
		m.observe(e.name, e.attrs)
	}
	return m
}

type protoElement struct {
	name     string
	attrs    []manifestAttr
	children [][]byte
}

func parseProtoElement(b []byte) (protoElement, error) {
	var e protoElement
	err := eachField(b, func(num int, wire int, data []byte, _ uint64) error {
		if wire != wireBytes {
			return nil
		}
		switch num {
		case 3:
			e.name = string(data)
		case 4:
			a, err := parseProtoAttr(data)
			if err != nil {
				return err
			}
			e.attrs = append(e.attrs, a)
		case 5:
			e.children = append(e.children, data)
		}
		return nil
	})
	return e, err
}

func parseProtoAttr(b []byte) (manifestAttr, error) {
	var a manifestAttr
	err := eachField(b, func(num int, wire int, data []byte, _ uint64) error {
		if wire != wireBytes {
			return nil
		}
		switch num {
		case 1:
			a.ns = string(data)
		case 2:
			a.name = string(data)
		case 3:
			a.value = string(data)
		}
		return nil
	})
	return a, err
}

func eachField(b []byte, fn func(num, wire int, data []byte, v uint64) error) error {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return errBadWire
		}
		b = b[n:]
		num := int(key >> 3)
		wire := int(key & 0x7)
		if num <= 0 {
			return errBadWire
		}
		switch wire {
		case wireVarint:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return errBadWire
			}
			b = b[n:]
			if err := fn(num, wire, nil, v); err != nil {
				return err
			}
		case wire64:
			if len(b) < 8 {
				return errBadWire
			}
			v := binary.LittleEndian.Uint64(b[:8])
			b = b[8:]
			if err := fn(num, wire, nil, v); err != nil {
				return err
			}
		case wire32:
			if len(b) < 4 {
				return errBadWire
			}
			v := uint64(binary.LittleEndian.Uint32(b[:4]))
			b = b[4:]
			if err := fn(num, wire, nil, v); err != nil {
				return err
			}
		case wireBytes:
			ln, n := binary.Uvarint(b)
			if n <= 0 {
				return errBadWire
			}
			b = b[n:]
			if ln > uint64(len(b)) {
				return errBadWire
			}
			data := b[:ln]
			b = b[ln:]
			if err := fn(num, wire, data, 0); err != nil {
				return err
			}
		default:
			return errBadWire
		}
	}
	return nil
}
