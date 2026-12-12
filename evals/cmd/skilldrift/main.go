// Command skilldrift compares a checkout's skills with an installation.
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type entry struct {
	digest     [32]byte
	executable bool
}

func inventory(dir string) (map[string]entry, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	files := map[string]entry{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if path == root || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file type: %s", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = entry{sha256.Sum256(data), info.Mode()&0111 != 0}
		return nil
	})
	return files, err
}

func compare(src, dst string) ([]string, error) {
	dirs, err := os.ReadDir(src)
	if err != nil {
		return nil, err
	}
	if _, err := os.ReadDir(dst); err != nil {
		return nil, err
	}
	var changes []string
	count := 0
	for _, d := range dirs {
		if !d.IsDir() || !strings.HasPrefix(d.Name(), "go-") {
			continue
		}
		count++
		name := d.Name()
		want, err := inventory(filepath.Join(src, name))
		if err != nil {
			return nil, err
		}
		if _, ok := want["SKILL.md"]; !ok {
			return nil, fmt.Errorf("missing source %s/SKILL.md", name)
		}
		target := filepath.Join(dst, name)
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			changes = append(changes, "missing "+name)
			continue
		}
		got, err := inventory(target)
		if err != nil {
			return nil, err
		}
		for path, v := range want {
			file := filepath.Join(name, path)
			if actual, ok := got[path]; !ok {
				changes = append(changes, "missing "+file)
			} else if actual != v {
				changes = append(changes, "changed "+file)
			}
			delete(got, path)
		}
		for path := range got {
			changes = append(changes, "extra "+filepath.Join(name, path))
		}
	}
	if count == 0 {
		return nil, fmt.Errorf("no skills under %s", src)
	}
	slices.Sort(changes)
	return changes, nil
}

func main() {
	src := flag.String("source", "../skills", "checkout skills directory")
	dst := flag.String("installed", "", "installed directory (default ~/.agents/skills)")
	flag.Parse()
	if *dst == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		*dst = filepath.Join(home, ".agents", "skills")
	}
	changes, err := compare(*src, *dst)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, line := range changes {
		fmt.Println(line)
	}
	if len(changes) > 0 {
		fmt.Fprintln(os.Stderr, "Review local edits before reinstalling. See README under npx skills.")
		os.Exit(1)
	}
	fmt.Println("Installed skills match the checkout.")
}
