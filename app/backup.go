package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"
)

const (
	backupLayout = "2006-01-02_15-04-05"
	keptBackups  = 3
)

// backupWorld copies the world of a server in the backups folder and removes the
// oldest copies. Nothing is done without a world, or when the last copy is up to date.
func backupWorld(ctx context.Context, s Server) error {
	name := s.Properties["level-name"]
	if name == "" {
		name = "world"
	}
	if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
		return errors.New("le dossier du monde n'est pas dans celui du serveur")
	}
	world, err := filepath.EvalSymlinks(path.Join(s.Path, name))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	changed, err := lastChange(world)
	if err != nil {
		return err
	}

	dir := path.Join(BackupsPath, path.Base(s.Path))
	if backups := listBackups(dir); len(backups) > 0 {
		last, _ := time.ParseInLocation(backupLayout, backups[len(backups)-1], time.Local)
		if !changed.Truncate(time.Second).After(last) {
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, "copy-*.part")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// The date is taken first: a change made during the copy is newer than it.
	date := time.Now().Format(backupLayout)
	if err := copyTree(ctx, world, path.Join(tmp, filepath.Base(name))); err != nil {
		return err
	}
	if err := os.Rename(tmp, path.Join(dir, date)); err != nil {
		return err
	}
	for backups := listBackups(dir); len(backups) > keptBackups; backups = backups[1:] {
		if err := os.RemoveAll(path.Join(dir, backups[0])); err != nil {
			return err
		}
	}
	return nil
}

// listBackups returns the names of the copies, oldest first. Other folders are ignored.
func listBackups(dir string) []string {
	var names []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if _, err := time.Parse(backupLayout, e.Name()); err == nil && e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func lastChange(dir string) (last time.Time, err error) {
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err == nil && d.Name() != "session.lock" && info.ModTime().After(last) {
			last = info.ModTime()
		}
		return err
	})
	return last, err
}

func copyTree(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(file string, d fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, file)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0700)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(file)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case !d.Type().IsRegular() || d.Name() == "session.lock":
			return nil
		}
		return copyFile(file, target)
	})
}
