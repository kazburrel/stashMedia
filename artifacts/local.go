package artifacts

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"app/media"
)

type Local struct{ Root string }

func (s *Local) Publish(ctx context.Context, key Key, name string) error {
	file, err := s.Open(ctx, key, name)
	if err != nil {
		return err
	}
	return file.Content.Close()
}

var segment = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (s *Local) directory(key Key) (string, error) {
	if !segment.MatchString(key.DownloadID) {
		return "", errors.New("invalid download key")
	}
	if key.ItemID == "" && key.RunID == "" {
		return filepath.Join(s.Root, key.DownloadID), nil
	}
	if !segment.MatchString(key.ItemID) || !segment.MatchString(key.RunID) {
		return "", errors.New("invalid media key")
	}
	return filepath.Join(s.Root, key.DownloadID, key.ItemID, key.RunID), nil
}
func (s *Local) Prepare(ctx context.Context, key Key) (media.Workspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := s.directory(key)
	if err != nil {
		return nil, err
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &workspace{dir: dir}, nil
}
func (s *Local) Open(ctx context.Context, key Key, name string) (File, error) {
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	if name != "result.mp4" && name != "result.gif" && name != "source.mp4" {
		return File{}, fs.ErrNotExist
	}
	dir, err := s.directory(key)
	if err != nil {
		return File{}, err
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return File{}, err
	}
	if !info.Mode().IsRegular() {
		return File{}, fs.ErrNotExist
	}
	input, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	return File{Name: name, Size: info.Size(), Modified: info.ModTime(), Content: input}, nil
}
func (s *Local) Remove(ctx context.Context, key Key) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := s.directory(key)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
func (s *Local) RemoveDownload(ctx context.Context, id string) error {
	return s.Remove(ctx, Key{DownloadID: id})
}
func (s *Local) Usage(ctx context.Context, key Key) (int64, error) {
	dir, err := s.directory(key)
	if err != nil {
		return 0, err
	}
	var size int64
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	return size, err
}

type workspace struct{ dir string }

func (w *workspace) Path(name string) string { return filepath.Join(w.dir, name) }
func (w *workspace) Size(name string, limit int64) (int64, error) {
	info, err := os.Lstat(w.Path(name))
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return 0, errors.New("invalid media file size")
	}
	return info.Size(), nil
}
func (w *workspace) Rename(old, name string) error { return os.Rename(w.Path(old), w.Path(name)) }
func (w *workspace) Remove(name string) error      { return os.Remove(w.Path(name)) }
