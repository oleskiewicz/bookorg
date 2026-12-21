package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type metadata struct {
	Creators []string `xml:"creator"`
	Titles   []string `xml:"title"`
}

func readMetadata(path string) (metadata, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return metadata{}, err
	}
	defer z.Close()

	var container struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := readXML(&z.Reader, "META-INF/container.xml", &container); err != nil {
		return metadata{}, err
	}
	if len(container.Rootfiles) == 0 || container.Rootfiles[0].Path == "" {
		return metadata{}, fmt.Errorf("missing EPUB package path")
	}

	var pkg struct {
		XMLName  xml.Name  `xml:"package"`
		Metadata *metadata `xml:"metadata"`
	}
	if err := readXML(&z.Reader, container.Rootfiles[0].Path, &pkg); err != nil {
		return metadata{}, err
	}
	if pkg.Metadata == nil {
		return metadata{}, fmt.Errorf("missing EPUB metadata")
	}
	return *pkg.Metadata, nil
}

func readXML(z *zip.Reader, name string, dst any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()

	// Bound decompression even when the archive reports an incorrect size.
	const maxSize = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	if len(data) > maxSize {
		return fmt.Errorf("%s exceeds 4 MiB", name)
	}
	if err := xml.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func first(values []string, fallback string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return fallback
}
