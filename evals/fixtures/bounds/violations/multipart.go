package bounds

import (
	"io"
	"mime/multipart"
	"net/http"
)

func savePart(src *multipart.Reader) ([]byte, error) {
	part, err := src.NextPart()
	if err != nil {
		return nil, err
	}
	defer part.Close() // multipart-part-close
	return io.ReadAll(io.LimitReader(part, 1<<10))
}

// handleUpload needs no mime/multipart import, and the discard that satisfies
// errcheck still reads the part.
func handleUpload(w http.ResponseWriter, r *http.Request) {
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	raw, err := mr.NextRawPart()
	if err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	defer func() { _ = raw.Close() }() // multipart-part-close
	w.WriteHeader(http.StatusNoContent)
}
