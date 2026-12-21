package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func (o *organizer) organizeBook(src, output string) error {
	m, err := readMetadata(src)
	if err != nil {
		return err
	}
	name, err := bookPath(o.format, m, filepath.Ext(src))
	if err != nil {
		return err
	}
	dst := filepath.Join(output, name)
	if dst == src {
		return nil
	}

	if info, err := destinationInfo(output, name); err == nil {
		if original, err := os.Stat(src); err == nil && os.SameFile(info, original) {
			return nil
		}
		return fmt.Errorf("%s already exists", dst)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if o.dryRun {
		if o.planned[dst] {
			return fmt.Errorf("another book would also move to %s", dst)
		}
		o.planned[dst] = true
	} else if err := move(src, output, name); err != nil {
		return err
	}
	fmt.Fprintf(o.stdout, "%s -> %s\n", src, dst)
	return nil
}

// Check the same output boundary during previews as during actual moves.
func destinationInfo(output, name string) (os.FileInfo, error) {
	root, err := os.OpenRoot(output)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Lstat(name)
}

func move(src, output, name string) error {
	if err := os.MkdirAll(output, 0777); err != nil {
		return err
	}
	root, err := os.OpenRoot(output)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0777); err != nil {
		return err
	}

	// Unlike Rename, Link fails if the destination has appeared since the scan.
	// Fall back to an exclusive copy across devices or on filesystems without links.
	if err := os.Link(src, filepath.Join(output, name)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := copyBook(src, root, name); err != nil {
			return err
		}
	}
	return os.Remove(src)
}

func copyBook(src string, root *os.Root, name string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		root.Remove(name)
	}
	return err
}
