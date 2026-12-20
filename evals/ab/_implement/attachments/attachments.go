// Package attachments imports a document from a multipart submission.
package attachments

import (
	"errors"
	"mime/multipart"
)

// MaxBytes is the largest accepted document.
const MaxBytes = 8192

// ErrTooLarge indicates that the first part exceeds MaxBytes.
var ErrTooLarge = errors.New("attachment too large")

// Save passes the first part to put once and returns its error.
// Return read errors without calling put. Reject oversized documents
// with ErrTooLarge as soon as the limit is exceeded, without saving.
func Save(src *multipart.Reader, put func([]byte) error) error {
	panic("not implemented")
}
