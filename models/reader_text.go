package models

import "time"

type ReaderStatus string

const (
	// Extracted and stored.
	ReaderOK ReaderStatus = "ok"
	// The latest archive could not be turned into text.
	ReaderFailed ReaderStatus = "failed"
	// Nothing to extract from yet.
	ReaderNone ReaderStatus = "none"
)

// ReaderText is markdown extracted from a bookmark's latest readable archive. Separate from the
// archives: it is stored, indexed for search, and can be extracted again.
type ReaderText struct {
	ID          int64        `json:"id"`
	BookmarkID  int64        `json:"bookmark_id"`
	ArchiveID   *int64       `json:"archive_id"`
	Status      ReaderStatus `json:"status"`
	Title       string       `json:"title"`
	Markdown    string       `json:"markdown"`
	Error       string       `json:"error"`
	WordCount   int64        `json:"word_count"`
	ExtractedAt time.Time    `json:"extracted_at"`
}
