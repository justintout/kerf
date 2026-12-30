package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxExtractedFileBytes = 128 << 20 // 128 MiB

func extractTarGzBinary(archivePath, memberName, dstPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(hdr.Name) != memberName {
			continue
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(tr, maxExtractedFileBytes+1))
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if n > maxExtractedFileBytes {
			return fmt.Errorf("extracted %s exceeds size limit", memberName)
		}
		return nil
	}
	return fmt.Errorf("archive does not contain %s", memberName)
}

func extractZipFiles(archivePath, dstDir string, allowed map[string]bool) ([]string, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	var extracted []string
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(zf.Name)
		// Reject traversal or unexpected nested entries.
		if strings.Contains(zf.Name, "..") || !allowed[base] {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		dstPath := filepath.Join(dstDir, base)
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		n, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractedFileBytes+1))
		closeOut := out.Close()
		closeIn := rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeOut != nil {
			return nil, closeOut
		}
		if closeIn != nil {
			return nil, closeIn
		}
		if n > maxExtractedFileBytes {
			return nil, fmt.Errorf("extracted %s exceeds size limit", base)
		}
		extracted = append(extracted, base)
	}
	return extracted, nil
}

func replaceFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(dir, ".kerf-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
