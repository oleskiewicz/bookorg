package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type organizer struct {
	dryRun, force  bool
	output, format string
	stdout, stderr io.Writer
	planned        map[string]bool
}

func run(args []string, stdout, stderr io.Writer) int {
	o := organizer{stdout: stdout, stderr: stderr}
	var version bool
	flags := flag.NewFlagSet("bookorg", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.BoolVar(&o.dryRun, "n", false, "show moves without changing files")
	flags.BoolVar(&o.dryRun, "dry-run", false, "same as -n")
	flags.BoolVar(&o.force, "f", false, "ignore .lastbookorg")
	flags.BoolVar(&o.force, "force", false, "same as -f")
	flags.StringVar(&o.output, "o", "", "move books to this directory")
	flags.StringVar(&o.output, "output-dir", "", "same as -o")
	flags.StringVar(&o.format, "fmt", "{author}/{title}", "relative path template without the extension")
	flags.BoolVar(&version, "V", false, "print version")
	flags.BoolVar(&version, "version", false, "same as -V")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: bookorg [options] [--] [directory ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if version {
		info, _ := debug.ReadBuildInfo()
		fmt.Fprintln(stdout, "bookorg", info.Main.Version)
		return 0
	}
	if _, err := bookPath(o.format, metadata{}, ".epub"); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if o.dryRun {
		o.planned = make(map[string]bool)
	}

	dirs := flags.Args()
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	status := 0
	for _, dir := range dirs {
		if err := o.organize(filepath.Clean(dir)); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", dir, err)
			status = 1
		}
	}
	return status
}

func (o *organizer) organize(dir string) error {
	output := dir
	if o.output != "" {
		output = filepath.Clean(o.output)
	}
	started := time.Now()
	marker := filepath.Join(dir, ".lastbookorg")
	var since time.Time
	if output == dir && !o.force {
		if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
			since = info.ModTime()
		}
	}

	// Finish the walk before moving anything into the tree being scanned.
	var books []string
	var failed bool
	report := func(path string, err error) {
		fmt.Fprintf(o.stderr, "%s: %v\n", path, err)
		failed = true
	}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			report(path, err)
			return nil
		}
		if path == dir && !entry.IsDir() {
			return errors.New("expected a directory")
		}
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".epub") {
			return nil
		}
		if !since.IsZero() {
			info, err := entry.Info()
			if err != nil {
				report(path, err)
				return nil
			}
			if !info.ModTime().After(since) {
				return nil
			}
		}
		books = append(books, path)
		return nil
	})
	if err != nil {
		return err
	}
	for _, path := range books {
		if err := o.organizeBook(path, output); err != nil {
			report(path, err)
		}
	}
	if failed {
		return errors.New("some files could not be organized")
	}
	if !o.dryRun && output == dir {
		return markRun(marker, started)
	}
	return nil
}

func markRun(path string, started time.Time) error {
	// Use the start time so edits made during the scan are picked up next time.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err == nil {
		if err := f.Close(); err != nil {
			return err
		}
	} else if errors.Is(err, fs.ErrExist) {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
	} else {
		return err
	}
	return os.Chtimes(path, started, started)
}
