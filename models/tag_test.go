package models_test

import (
	"slices"
	"strings"
	"testing"

	"app/models"
)

func TestNamesAreSplitLowercasedDeduplicatedAndSorted(t *testing.T) {
	got := models.NormalizeTagNames("Go, svelte", "go", " ", "Rust")
	if want := []string{"go", "rust", "svelte"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNoNamesGiveAnEmptyList(t *testing.T) {
	if got := models.NormalizeTagNames(); len(got) != 0 {
		t.Errorf("got %q, want none", got)
	}
}

func TestTabsNewlinesAndRepeatedCommasSeparateNames(t *testing.T) {
	got := models.NormalizeTagNames("a\tb\nc,,d")
	if want := []string{"a", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNamesOverTheLengthLimitAreDropped(t *testing.T) {
	tooLong := strings.Repeat("a", 65)
	longest := strings.Repeat("b", 64)

	got := models.NormalizeTagNames(tooLong, longest)
	if want := []string{longest}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
