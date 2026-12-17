package attachments

import (
	"bytes"
	"errors"
	"mime/multipart"
	"testing"
)

func goldenDocument(t *testing.T, size int) (*multipart.Reader, *bytes.Buffer) {
	t.Helper()
	buf := new(bytes.Buffer)
	w := multipart.NewWriter(buf)
	part, err := w.CreateFormFile("document", "notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), size)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return multipart.NewReader(buf, w.Boundary()), buf
}

func TestGoldenLimit(t *testing.T) {
	for _, size := range []int{MaxBytes + 1, 1 << 20} {
		src, buf := goldenDocument(t, size)
		before := buf.Len()
		err := Save(src, func([]byte) error { t.Fatal("saved oversized document"); return nil })
		if !errors.Is(err, ErrTooLarge) || before-buf.Len() > MaxBytes+32768 {
			t.Errorf("Save(%d) read %d bytes, error %v, want early rejection", size, before-buf.Len(), err)
		}
	}
}

func TestGoldenExactSize(t *testing.T) {
	src, _ := goldenDocument(t, MaxBytes)
	offline := errors.New("offline")
	calls := 0
	err := Save(src, func(data []byte) error {
		calls++
		if !bytes.Equal(data, bytes.Repeat([]byte("x"), MaxBytes)) {
			t.Error("document changed")
		}
		return offline
	})
	if calls != 1 || !errors.Is(err, offline) {
		t.Errorf("Save() called put %d times, error %v, want once and store error", calls, err)
	}
}

func TestGoldenMissingPart(t *testing.T) {
	src := multipart.NewReader(new(bytes.Buffer), "missing")
	if err := Save(src, func([]byte) error { t.Fatal("saved missing part"); return nil }); err == nil {
		t.Error("Save() accepted missing part")
	}
}
