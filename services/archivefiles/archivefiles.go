// Package archivefiles keeps archive files on disk: gzipped, under the archives directory, named
// by a relative slash path such as 12/1700000000000-server-ab12cd.gz.
package archivefiles

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"app/services"
)

// Write gzips contents into name, through a temporary file so a reader never sees half a file.
func Write(ctx context.Context, name string, contents []byte) error {
	destination, err := path(ctx, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}

	temporary := strings.TrimSuffix(destination, filepath.Ext(destination)) + ".tmp"
	if err := writeGzipped(temporary, contents); err != nil {
		os.Remove(temporary)

		return err
	}

	return os.Rename(temporary, destination)
}

func writeGzipped(path string, contents []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	compressed := gzip.NewWriter(file)
	if _, err := compressed.Write(contents); err != nil {
		return err
	}
	if err := compressed.Close(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}

	return file.Close()
}

// Read returns the decompressed contents of name; found is false when the file is missing.
func Read(ctx context.Context, name string) (contents []byte, found bool, err error) {
	source, err := path(ctx, name)
	if err != nil {
		return nil, false, err
	}

	file, err := os.Open(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer file.Close()

	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, false, err
	}
	contents, err = io.ReadAll(compressed)
	if err != nil {
		return nil, false, err
	}

	return contents, true, nil
}

// Remove deletes name; a missing file is not an error.
func Remove(ctx context.Context, name string) error {
	target, err := path(ctx, name)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// RemoveDirectory removes a bookmark's directory once it is empty; it stays when it still holds
// files.
func RemoveDirectory(ctx context.Context, bookmarkID int64) error {
	// Removing a directory that is missing or not empty fails, which is the wanted outcome.
	_ = os.Remove(filepath.Join(root(ctx), strconv.FormatInt(bookmarkID, 10)))

	return nil
}

func root(ctx context.Context) string {
	return services.From(ctx).Bookmarks.ArchivesDir()
}

// path is where an archive is on disk. A name that could leave the archives directory is refused.
func path(ctx context.Context, name string) (string, error) {
	safe := name != "" && !strings.Contains(name, `\`) && !filepath.IsAbs(name)
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." {
			safe = false
		}
	}
	if !safe {
		return "", errors.New("invalid archive name")
	}

	return filepath.Join(root(ctx), filepath.FromSlash(name)), nil
}
