package images_test

import (
	"testing"

	"app/services/images"
)

func TestTheImageTypeComesFromTheFirstBytes(t *testing.T) {
	types := map[string]string{
		"\x89PNG\x01\x02\x03":             "image/png",
		"\xFF\xD8\xFF\xE0\x01":            "image/jpeg",
		"GIF89a":                          "image/gif",
		"\x00\x00\x01\x00\x01":            "image/x-icon",
		"RIFF\x10\x00\x00\x00WEBPVP8 ":    "image/webp",
		"RIFF\x10\x00\x00\x00WAVE":        "application/octet-stream",
		`<?xml version="1.0"?><SVG/>`:     "image/svg+xml",
		"<html><script>alert(1)</script>": "application/octet-stream",
		"":                                "application/octet-stream",
	}
	for contents, want := range types {
		if got := images.ImageType([]byte(contents)); got != want {
			t.Errorf("%q is %s, want %s", contents, got, want)
		}
	}
}
