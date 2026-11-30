package main

import (
	"bytes"
	"errors"
	"image"
	"testing"
)

func TestImageDecoders_onlyPNGAndJPEGAreRegistered(t *testing.T) {
	for name, header := range map[string][]byte{
		"gif":  []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"),
		"bmp":  []byte("BM\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"),
		"webp": []byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
		"tiff": []byte("II*\x00\x08\x00\x00\x00"),
	} {
		if _, format, err := image.DecodeConfig(bytes.NewReader(header)); !errors.Is(err, image.ErrFormat) {
			t.Errorf("%s header decoded as %q (err %v), want image.ErrFormat: a decoder beyond PNG and JPEG is registered in the binary", name, format, err)
		}
	}
}
