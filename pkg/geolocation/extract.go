package geolocation

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path"

	"github.com/oschwald/geoip2-golang/v2"
)

// SaveDatabase writes the database from r to dbPath and checks that it answers. r has the .mmdb
// file itself, or a gzip or tar.gz archive with it. Neither the file nor what the archive unpacks
// to may be larger than limit bytes. After an error the file at dbPath is not usable.
func SaveDatabase(r io.Reader, dbPath string, limit int64) error {
	content := bufio.NewReader(r)
	var err error
	if magic, _ := content.Peek(2); bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		err = extract(content, dbPath, limit)
	} else {
		err = saveFile(content, dbPath, limit)
	}
	if err != nil {
		return err
	}
	return checkDatabase(dbPath)
}

// extract unpacks the first .mmdb file of an archive. No other name from the archive is used.
func extract(archive io.Reader, dbPath string, limit int64) error {
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("failed to read the archive: %w", err)
	}
	// The limit is also for the files that are skipped.
	content := bufio.NewReader(http.MaxBytesReader(nil, unzipped, limit))
	if !isTar(content) {
		return saveFile(content, dbPath, limit)
	}

	files := tar.NewReader(content)
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the archive has no .mmdb file")
		}
		if err != nil {
			return fmt.Errorf("failed to read the archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg || path.Ext(header.Name) != ".mmdb" {
			continue
		}
		if err := saveFile(files, dbPath, limit); err != nil {
			return err
		}
		// gzip compares the checksum at the end.
		if _, err := io.Copy(io.Discard, content); err != nil {
			return fmt.Errorf("failed to read the archive: %w", err)
		}
		return nil
	}
}

func isTar(content *bufio.Reader) bool {
	const magicOffset = 257
	magic := []byte("ustar")
	header, _ := content.Peek(magicOffset + len(magic))
	return bytes.HasSuffix(header, magic)
}

// saveFile has its own limit: a sparse file in a tar archive is larger than what is read for it.
func saveFile(r io.Reader, dbPath string, limit int64) error {
	out, err := os.Create(dbPath)
	if err != nil {
		return fmt.Errorf("failed to create the database file: %w", err)
	}
	_, err = io.Copy(out, http.MaxBytesReader(nil, io.NopCloser(r), limit))
	if err == nil {
		err = out.Sync()
	}
	if err := errors.Join(err, out.Close()); err != nil {
		return fmt.Errorf("failed to save the database file: %w", err)
	}
	return nil
}

// checkDatabase opens the file and looks one address up. The address need not be in it.
func checkDatabase(dbPath string) error {
	db, err := geoip2.Open(dbPath)
	if db != nil {
		defer func() { _ = db.Close() }() // also with an error: the type of the database is unknown
	}
	if err == nil {
		_, err = db.City(netip.AddrFrom4([4]byte{8, 8, 8, 8}))
	}
	if err != nil {
		return fmt.Errorf("the file is not a usable GeoLite2 City database: %w", err)
	}
	return nil
}
