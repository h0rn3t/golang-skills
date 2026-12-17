# Archive Entries

> Sources: `archive/tar`, `archive/zip`, and `os` (`Root`) package docs
> Authority: normative for the extraction checks
> Last verified: 2026-10-30

Check every entry's name, type and size. Create parents with `root.MkdirAll`.
Avoid `os.MkdirAll(filepath.Join(dest, dir))` because it bypasses the root.
Reject links. Enforce a total size cap.

```go
func extract(root *os.Root, tr *tar.Reader, limit int64) error {
    for {
        hdr, err := tr.Next()
        if errors.Is(err, io.EOF) {
            return nil
        }
        if err != nil {
            return err
        }
        switch hdr.Typeflag {
        case tar.TypeReg: // extracted below
        case tar.TypeSymlink, tar.TypeLink:
            return fmt.Errorf("tar entry %q: links are not extracted", hdr.Name)
        default:
            continue // directories come from MkdirAll; devices and pax headers are skipped
        }
        if limit -= hdr.Size; limit < 0 {
            return errors.New("archive exceeds the size limit")
        }
        if err := root.MkdirAll(path.Dir(hdr.Name), 0o750); err != nil {
            return err // "../x" and "/x" escape the root and fail here
        }
        f, err := root.Create(hdr.Name)
        if err != nil {
            return err
        }
        _, err = io.Copy(f, tr)
        if err = errors.Join(err, f.Close()); err != nil {
            return err
        }
    }
}
```

For `archive/zip`, check `f.Mode().IsRegular()`. Check `f.UncompressedSize64`
against the cap. Resolve each name through the root.
