# bookorg

bookorg recursively organises EPUB files by author and title. It reads the
metadata inside each book and moves the file without changing its contents.
The project started as a fork of [mack](https://github.com/cdown/mack).

## Installation

Build from the checkout with Go 1.25 or newer. Only the standard library is needed.

    go install .

For development, run `go test ./...` and `go build .`.

## Usage

Preview moves in the current directory and its subdirectories, then apply them.

    bookorg -n
    bookorg

By default, each input directory is organised in place using
`{author}/{title}`. A book by Jane Austen might move to
`Jane Austen/Persuasion.epub`. The original extension is appended automatically.
Missing creators and titles become `Unknown` and `Untitled`.

To collect books from several directories in one library, preview a flat
layout with `--fmt` and `-o` (`--output-dir`).

    bookorg -n --fmt '{author} - {title}' -o ~/Library -- ~/Library ~/Documents ~/Downloads

Remove `-n` (`--dry-run`) to move the books. Put options before the directory
names. Templates are relative to the output directory and support only
`{author}` and `{title}`. Each path component is limited to 64 characters
before the extension.

Successful in-place runs record a timestamp in `.lastbookorg`. Use `-f`
(`--force`) to rescan older files, for example after changing the template.
Moves to a different directory always scan all EPUBs.

If a destination exists, bookorg leaves both files in place. It reports errors
on standard error, continues with other books, and exits with status 1 if any
book failed. A failed scan leaves that directory's timestamp unchanged.
