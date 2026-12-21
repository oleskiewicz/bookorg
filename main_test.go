package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Use a nested, non-default package path and real XML namespaces.
func epub(t *testing.T, path, fields string) []byte {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	add := func(name, text string) {
		t.Helper()
		w, err := z.Create(name)
		check(t, err)
		_, err = io.WriteString(w, text)
		check(t, err)
	}
	add("META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
		<rootfiles><rootfile full-path="Book/content.opf"/></rootfiles>
	</container>`)
	add("Book/content.opf", `<package xmlns="http://www.idpf.org/2007/opf">
		<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">`+fields+`</metadata>
	</package>`)
	check(t, z.Close())
	check(t, os.MkdirAll(filepath.Dir(path), 0755))
	check(t, os.WriteFile(path, data.Bytes(), 0644))
	return data.Bytes()
}

func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if got := run(args, &stdout, &stderr); got != want || (want == 0) != (stderr.Len() == 0) {
		t.Fatalf("bookorg %q: exit %d (want %d), stdout %q, stderr %q", args, got, want, stdout.String(), stderr.String())
	}
	return filepath.ToSlash(stdout.String())
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected %s to be absent, got %v", path, err)
	}
}

func contents(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("%s contents changed", path)
	}
}

func TestOrganize(t *testing.T) {
	t.Chdir(t.TempDir())
	src := filepath.FromSlash("downloads/books/1.EPUB")
	book := epub(t, src, `<dc:creator>  Urszula   Ł. </dc:creator><dc:creator>Other</dc:creator>
		<dc:title>One/Two &amp; Three...</dc:title><dc:title>Subtitle</dc:title>`)
	check(t, os.WriteFile("ignore.pdf", []byte("pdf"), 0644))
	const dst = "Urszula Ł/One_Two _ Three.EPUB"
	const want = "downloads/books/1.EPUB -> " + dst + "\n"
	if got := invoke(t, 0, "-n"); got != want {
		t.Fatalf("dry run = %q, want %q", got, want)
	}
	contents(t, src, book)
	absent(t, "Urszula Ł")
	absent(t, ".lastbookorg")

	if got := invoke(t, 0); got != want {
		t.Fatalf("moves = %q, want %q", got, want)
	}
	absent(t, src)
	contents(t, dst, book)
	contents(t, "ignore.pdf", []byte("pdf"))
	contents(t, ".lastbookorg", nil)
	if got := invoke(t, 0, "--force"); got != "" {
		t.Fatalf("unexpected second move: %s", got)
	}
}

func TestMultipleInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	a := epub(t, "in/1.epub", "<dc:title>First</dc:title>")
	b := epub(t, "-more/2.epub", "<dc:creator>Second</dc:creator>")
	args := []string{"--fmt", "{author} - {title}", "-o", "library", "--", "in", "-more"}
	dry := invoke(t, 0, append([]string{"--dry-run"}, args...)...)
	absent(t, "library")
	if got := invoke(t, 0, args...); got != dry {
		t.Fatalf("moves %q differ from preview %q", got, dry)
	}
	contents(t, "library/Unknown - First.epub", a)
	contents(t, "library/Second - Untitled.epub", b)
	absent(t, "in/1.epub")
	absent(t, "-more/2.epub")
	absent(t, "in/.lastbookorg")
	absent(t, "library/.lastbookorg")
}

func TestIncremental(t *testing.T) {
	t.Chdir(t.TempDir())
	old := epub(t, "old.epub", "<dc:title>Old</dc:title>")
	check(t, os.WriteFile(".lastbookorg", nil, 0644))
	then := time.Now().Add(-time.Hour)
	check(t, os.Chtimes("old.epub", then, then))
	check(t, os.Chtimes(".lastbookorg", then, then))
	newBook := epub(t, "new.epub", "<dc:title>New</dc:title>")
	invoke(t, 0)
	contents(t, "old.epub", old)
	contents(t, "Unknown/New.epub", newBook)
	invoke(t, 0, "-f")
	contents(t, "Unknown/Old.epub", old)
}

func TestErrorsDoNotOverwriteOrSkipOtherBooks(t *testing.T) {
	t.Chdir(t.TempDir())
	check(t, os.WriteFile("bad.epub", []byte("broken"), 0644))
	epub(t, "malformed.epub", "<dc:title>")
	a := epub(t, "first.epub", "")
	b := epub(t, "second.epub", "<dc:creator>Unknown</dc:creator>")
	const dst = "Unknown/Untitled.epub"
	if got := invoke(t, 1, "-n"); got != "first.epub -> "+dst+"\n" {
		t.Fatalf("unexpected preview for duplicate books: %q", got)
	}
	absent(t, dst)
	invoke(t, 1)
	contents(t, dst, a)
	contents(t, "second.epub", b)
	contents(t, "bad.epub", []byte("broken"))
	absent(t, ".lastbookorg")
}

func TestInvalidFormat(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, format := range []string{"", "{oops}", "{title", "/absolute", "a/../{author}"} {
		invoke(t, 2, "--fmt", format)
	}
	absent(t, ".lastbookorg")
}

func TestUnsafeMetadata(t *testing.T) {
	t.Chdir(t.TempDir())
	m := metadata{Creators: []string{".."}, Titles: []string{"escape"}}
	if _, err := bookPath("{author}/{title}", m, ".epub"); err == nil {
		t.Fatal("accepted parent directory")
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, "Author"); err != nil {
		t.Skip(err)
	}
	book := epub(t, "in.epub", "<dc:creator>Author</dc:creator>")
	invoke(t, 1, "-n")
	invoke(t, 1)
	contents(t, "in.epub", book)
	absent(t, filepath.Join(outside, "Untitled.epub"))
}

func TestOversizedPackage(t *testing.T) {
	t.Chdir(t.TempDir())
	epub(t, "large.epub", strings.Repeat(" ", 4<<20))
	invoke(t, 1)
	absent(t, "Unknown")
	absent(t, ".lastbookorg")
}

func TestLongTitle(t *testing.T) {
	m := metadata{Titles: []string{strings.Repeat("本", 80)}}
	got, err := bookPath("{title}", m, ".epub")
	check(t, err)
	if got != strings.Repeat("本", 64)+".epub" {
		t.Fatalf("unexpected truncated name: %q", got)
	}
}

func TestCopyBook(t *testing.T) {
	t.Chdir(t.TempDir())
	book := epub(t, "in.epub", "")
	root, err := os.OpenRoot(".")
	check(t, err)
	defer root.Close()
	check(t, copyBook("in.epub", root, "out.epub"))
	if err := copyBook("in.epub", root, "out.epub"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected destination conflict, got %v", err)
	}
	contents(t, "out.epub", book)
	contents(t, "in.epub", book)
}
