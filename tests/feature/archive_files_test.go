package feature_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"app/services"
	"app/services/archivefiles"
	"app/tests"
)

func TestArchiveFilesAreKeptGzipped(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	directory := services.From(ctx).Bookmarks.ArchivesDir()
	contents := bytes.Repeat([]byte("<p>Hello</p>"), 1000)

	if err := archivefiles.Write(ctx, "12/1700000000000-server-ab12cd.gz", contents); err != nil {
		t.Fatal(err)
	}

	read, found, err := archivefiles.Read(ctx, "12/1700000000000-server-ab12cd.gz")
	if err != nil || !found || !bytes.Equal(read, contents) {
		t.Errorf("read %d bytes (found: %t): %v", len(read), found, err)
	}
	file, err := os.Open(filepath.Join(directory, "12", "1700000000000-server-ab12cd.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	stat, _ := file.Stat()
	if stat.Size() >= int64(len(contents)) {
		t.Errorf("the file is not compressed: %d bytes", stat.Size())
	}
	compressed, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := io.ReadAll(compressed); !bytes.Equal(plain, contents) {
		t.Error("the file does not hold the contents")
	}
	if entries, _ := os.ReadDir(filepath.Join(directory, "12")); len(entries) != 1 {
		t.Errorf("temporary files are left: %v", entries)
	}
}

func TestAMissingArchiveFileIsNotAnError(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	if contents, found, err := archivefiles.Read(ctx, "12/missing.gz"); err != nil || found || contents != nil {
		t.Errorf("read %q (found: %t): %v", contents, found, err)
	}
	if err := archivefiles.Remove(ctx, "12/missing.gz"); err != nil {
		t.Error(err)
	}
	if err := archivefiles.RemoveDirectory(ctx, 12); err != nil {
		t.Error(err)
	}
}

func TestABookmarksDirectoryIsRemovedOnceEmpty(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	directory := filepath.Join(services.From(ctx).Bookmarks.ArchivesDir(), "7")
	for _, name := range []string{"7/first.gz", "7/second.gz"} {
		if err := archivefiles.Write(ctx, name, []byte("contents")); err != nil {
			t.Fatal(err)
		}
	}

	if err := archivefiles.Remove(ctx, "7/first.gz"); err != nil {
		t.Fatal(err)
	}
	if err := archivefiles.RemoveDirectory(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := archivefiles.Read(ctx, "7/second.gz"); !found {
		t.Error("a directory that still holds a file was removed")
	}

	if err := archivefiles.Remove(ctx, "7/second.gz"); err != nil {
		t.Fatal(err)
	}
	if err := archivefiles.RemoveDirectory(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Errorf("the empty directory was kept: %v", err)
	}
}

func TestArchiveNamesCannotLeaveTheArchivesDirectory(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	for _, name := range []string{
		"",
		"/etc/passwd",
		"../outside.gz",
		"12/../../outside.gz",
		"12/./file.gz",
		"12//file.gz",
		"12/",
		`12\file.gz`,
	} {
		if err := archivefiles.Write(ctx, name, []byte("contents")); err == nil {
			t.Errorf("%q was written", name)
		}
		if _, _, err := archivefiles.Read(ctx, name); err == nil {
			t.Errorf("%q was read", name)
		}
		if err := archivefiles.Remove(ctx, name); err == nil {
			t.Errorf("%q was removed", name)
		}
	}
}
