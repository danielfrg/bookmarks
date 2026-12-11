package metadata_test

import (
	"testing"

	"app/services/metadata"
)

func TestMetadataComesFromTheHead(t *testing.T) {
	html := `<html><head>
        <title>  Page
            title </title>
        <meta name="Description" content=" The description ">
        <meta property="og:description" content="OG description">
        <meta property="og:image" content="/img/cover.png">
        <meta property="og:image" content="/img/second.png">
        </head><body><title>Not this</title><meta name="description" content="nor this"></body></html>`

	found := metadata.Parse(html, "https://example.com/blog/post")

	want := metadata.Metadata{
		Title:           "Page title",
		Description:     "The description",
		PreviewImageURL: "https://example.com/img/cover.png",
	}
	if found != want {
		t.Errorf("got %+v, want %+v", found, want)
	}
}

func TestTheOGDescriptionIsTheFallback(t *testing.T) {
	html := `<head><meta name="og:description" content="From OG"><meta property="og:image" content="https://cdn.example.net/a.jpg"></head>`

	found := metadata.Parse(html, "https://example.com/")

	want := metadata.Metadata{Description: "From OG", PreviewImageURL: "https://cdn.example.net/a.jpg"}
	if found != want {
		t.Errorf("got %+v, want %+v", found, want)
	}
	if empty := metadata.Parse("", "https://example.com/"); empty != (metadata.Metadata{}) {
		t.Errorf("an empty page has metadata: %+v", empty)
	}
}
