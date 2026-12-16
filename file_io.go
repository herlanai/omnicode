package main

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Share at most one idle scratch buffer per application. Concurrent operations
// never wait for the buffer, and document contents never alias it.
type fileIO struct{ idle chan []byte }

func newFileIO() fileIO { return fileIO{idle: make(chan []byte, 1)} }

func (fs fileIO) copy(dst io.Writer, src io.Reader, limit int64) (int64, error) {
	var buf []byte
	select {
	case buf = <-fs.idle:
	default:
		buf = make([]byte, 32<<10)
	}
	n, err := io.CopyBuffer(dst, io.LimitReader(src, limit), buf)
	select {
	case fs.idle <- buf:
	default:
	}
	return n, err
}

// Hash the exact on-disk representation without converting the entire
// string to a second, file-sized byte slice.
func (fs fileIO) hashText(text string) (sum [32]byte) {
	h := sha256.New()
	// strings.Reader and SHA-256 have no I/O failures.
	_, _ = fs.copy(h, strings.NewReader(text), int64(len(text)))
	h.Sum(sum[:0])
	return sum
}

func (fs fileIO) digest(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return sum, err
	}
	if !info.Mode().IsRegular() {
		return sum, errors.New("只能打开普通文本文件")
	}
	h := sha256.New()
	n, err := fs.copy(h, f, info.Size()+1)
	if err != nil {
		return sum, err
	}
	if n != info.Size() {
		return sum, errConflict
	}
	h.Sum(sum[:0])
	return sum, nil
}

func (fs fileIO) readText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("只能打开普通文本文件")
	}
	text, err := fs.readString(f, info.Size())
	if err != nil {
		return "", err
	}
	if len(text) > maxFileSize || strings.IndexByte(text, 0) >= 0 || !utf8.ValidString(text) {
		return "", errors.New("不支持的文件：请使用 UTF-8 文本")
	}
	return text, nil
}

func (fs fileIO) readString(r io.Reader, size int64) (string, error) {
	if size < 0 || size > maxFileSize {
		return "", errors.New("文件超过 8 MiB，暂不支持打开")
	}
	var out strings.Builder
	out.Grow(int(size))
	_, err := fs.copy(&out, r, maxFileSize+1)
	return out.String(), err
}
