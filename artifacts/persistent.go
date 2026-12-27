package artifacts

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/storage"

	"app/media"
)

type Persistent struct {
	Scratch *Local
	Disk    string
}

func (s *Persistent) Prepare(ctx context.Context, key Key) (media.Workspace, error) {
	if _, err := s.prefix(key); err != nil {
		return nil, err
	}
	if err := s.pruneScratch(ctx); err != nil {
		return nil, err
	}
	return s.Scratch.Prepare(ctx, key)
}

func (s *Persistent) pruneScratch(ctx context.Context) error {
	cutoff := date.Now(ctx).Add(-15 * time.Minute)
	err := filepath.WalkDir(s.Scratch.Root, func(location string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if os.IsNotExist(walkErr) {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(s.Scratch.Root, location)
		if err != nil {
			return err
		}
		if len(strings.Split(relative, string(filepath.Separator))) != 3 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		// Jobs expire after four minutes; older private scratch belongs to interrupted work...
		if info.ModTime().Before(cutoff) {
			if err := os.RemoveAll(location); err != nil {
				return err
			}
			removeEmptyParents(location)
		}
		return filepath.SkipDir
	})
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (s *Persistent) Usage(ctx context.Context, key Key) (int64, error) {
	return s.Scratch.Usage(ctx, key)
}
func (s *Persistent) prefix(key Key) (string, error) {
	if _, err := s.Scratch.directory(key); err != nil {
		return "", err
	}
	return path.Join("downloads", key.DownloadID, key.ItemID, key.RunID), nil
}
func (s *Persistent) Publish(ctx context.Context, key Key, name string) error {
	if name != "result.mp4" && name != "result.gif" {
		return fs.ErrInvalid
	}
	prefix, err := s.prefix(key)
	if err != nil {
		return err
	}
	file, err := s.Scratch.Open(ctx, key, name)
	if err != nil {
		return err
	}
	writeErr := storage.Use(s.Disk).WriteStream(ctx, path.Join(prefix, name), file.Content)
	closeErr := file.Content.Close()
	if err := errors.Join(writeErr, closeErr, ctx.Err()); err != nil {
		return err
	}
	return s.removeScratch(ctx, key)
}
func (s *Persistent) Open(ctx context.Context, key Key, name string) (File, error) {
	if name != "result.mp4" && name != "result.gif" {
		return File{}, fs.ErrInvalid
	}
	prefix, err := s.prefix(key)
	if err != nil {
		return File{}, err
	}
	file, err := storage.Use(s.Disk).ReadStream(ctx, path.Join(prefix, name))
	if errors.Is(err, fs.ErrNotExist) {
		return s.Scratch.Open(ctx, key, name)
	}
	if err != nil {
		return File{}, err
	}
	return File{Name: name, Size: file.Size, Modified: file.LastModified, Content: file}, nil
}
func (s *Persistent) Remove(ctx context.Context, key Key) error {
	prefix, err := s.prefix(key)
	if err != nil {
		return err
	}
	return errors.Join(s.removeScratch(ctx, key), storage.Use(s.Disk).DeleteDirectory(ctx, prefix))
}

func (s *Persistent) removeScratch(ctx context.Context, key Key) error {
	if err := s.Scratch.Remove(ctx, key); err != nil {
		return err
	}
	if key.ItemID != "" {
		directory, _ := s.Scratch.directory(key)
		removeEmptyParents(directory)
	}
	return nil
}
func removeEmptyParents(directory string) {
	_ = os.Remove(filepath.Dir(directory))
	_ = os.Remove(filepath.Dir(filepath.Dir(directory)))
}
func (s *Persistent) RemoveDownload(ctx context.Context, id string) error {
	return s.Remove(ctx, Key{DownloadID: id})
}
