package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

func cleanField(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune(" .-(),", r) {
			return r
		}
		return '_'
	}, value)
}

var dots = regexp.MustCompile(`\.{2,}`)

func bookPath(format string, m metadata, ext string) (string, error) {
	name := strings.NewReplacer(
		"{author}", cleanField(first(m.Creators, "Unknown")),
		"{title}", cleanField(first(m.Titles, "Untitled")),
	).Replace(format)
	if strings.ContainsAny(name, "{}") {
		return "", fmt.Errorf("invalid format %q: expected {author} or {title}", format)
	}

	parts := strings.Split(filepath.ToSlash(name), "/")
	for i, part := range parts {
		if r := []rune(part); len(r) > 64 {
			part = string(r[:64])
		}
		part = strings.TrimRight(dots.ReplaceAllString(part, "."), ". ")
		if part == "" {
			return "", fmt.Errorf("empty or unsafe path component in %q", name)
		}
		parts[i] = part
	}
	path := filepath.FromSlash(strings.Join(parts, "/")) + ext
	if !filepath.IsLocal(path) {
		return "", fmt.Errorf("expected a relative book path, got %q", path)
	}
	return path, nil
}
