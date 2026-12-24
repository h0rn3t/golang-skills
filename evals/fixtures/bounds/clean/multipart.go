package boundsclean

import (
	"errors"
	"io"
	"mime/multipart"
	"os"
)

// saveParts closes the file it writes and no part.
func saveParts(src *multipart.Reader, name string) error {
	out, err := os.Create(name)
	if err != nil {
		return err
	}
	defer out.Close()
	for {
		part, err := src.NextPart()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(part, maxBody+1))
		if err != nil {
			return err
		}
		if n > maxBody {
			return errTooLarge
		}
	}
}
