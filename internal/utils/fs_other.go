//go:build !unix

package utils

import (
	"errors"
	"fmt"
	"os"
)

func openOutputFile(path string, force bool) (*os.File, error) {
	if force {
		infoPre, err := os.Lstat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil && infoPre.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("output file %s is a symlink; refusing to overwrite", SanitizePath(path))
		}
	}

	flags := os.O_WRONLY | os.O_CREATE
	if !force {
		flags |= os.O_EXCL
	}

	f, err := os.OpenFile(path, flags, 0644)
	if err != nil {
		return nil, err
	}

	if force {
		infoPost, err := os.Lstat(path)
		if err != nil {
			return nil, errors.Join(err, f.Close())
		}
		if infoPost.Mode()&os.ModeSymlink != 0 {
			return nil, errors.Join(fmt.Errorf("output file %s is a symlink; refusing to overwrite", SanitizePath(path)), f.Close())
		}

		infoF, err := f.Stat()
		if err != nil {
			return nil, errors.Join(err, f.Close())
		}

		if !os.SameFile(infoF, infoPost) {
			return nil, errors.Join(fmt.Errorf("output file %s was replaced during open; refusing to overwrite", SanitizePath(path)), f.Close())
		}

		if err := f.Truncate(0); err != nil {
			return nil, errors.Join(err, f.Close())
		}
	}

	return f, nil
}
