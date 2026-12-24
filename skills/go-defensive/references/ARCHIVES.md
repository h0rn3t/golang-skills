# Archive Entries

> Sources: `archive/tar`, `archive/zip`, and `os` (`Root`) package docs
> Authority: normative for the extraction checks
> Last verified: 2026-10-30

Check every entry's name, type and size. Create parents with `root.MkdirAll`.
Avoid `os.MkdirAll(filepath.Join(dest, dir))` because it bypasses the root.
Reject links. Cap the total size and the entry count. Empty files add no bytes
but still use inodes and time.

```go
const maxEntries = 10_000 // set it from the largest archive you accept

func extract(root *os.Root, tr *tar.Reader, limit int64) error {
    for entries := 0; ; entries++ {
        hdr, err := tr.Next()
        if errors.Is(err, io.EOF) {
            return nil
        }
        if err != nil {
            return err
        }
        if entries == maxEntries {
            return errors.New("archive has too many entries")
        }
        if limit -= hdr.Size; limit < 0 { // every type: Next also reads the data of an entry you skip
            return errors.New("archive exceeds the size limit")
        }
        switch hdr.Typeflag {
        case tar.TypeReg: // extracted below
        case tar.TypeSymlink, tar.TypeLink:
            return fmt.Errorf("tar entry %q: links are not extracted", hdr.Name)
        default:
            continue // directories come from MkdirAll; devices and pax headers are skipped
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

For `archive/zip`, check `len(zr.File)` first. Check `f.Mode().IsRegular()`.
Check `f.UncompressedSize64` against what remains of the cap.
Resolve each name through the root.
