package projectfile

import (
	"io/fs"
	"os"
)

// calls opens a project's folder and makes each call a Reader makes on an
// *os.Root or an opened file. OS makes them on the file system; embed it to
// change one of them.
type calls interface {
	// OpenProject opens the folder of a project.
	OpenProject(path string) (*os.Root, error)
	Lstat(dir *os.Root, name string) (fs.FileInfo, error)
	OpenRoot(dir *os.Root, name string) (*os.Root, error)
	// StatFolder looks at the opened folder itself.
	StatFolder(dir *os.Root) (fs.FileInfo, error)
	OpenFile(dir *os.Root, name string, flag int, perm fs.FileMode) (*os.File, error)
	Stat(file *os.File) (fs.FileInfo, error)
}

// OS makes a Reader's calls on the file system, through os.Root.
type OS struct{}

// OpenProject is os.OpenRoot.
func (OS) OpenProject(path string) (*os.Root, error) { return os.OpenRoot(path) }

// Lstat is dir.Lstat.
func (OS) Lstat(dir *os.Root, name string) (fs.FileInfo, error) { return dir.Lstat(name) }

// OpenRoot is dir.OpenRoot.
func (OS) OpenRoot(dir *os.Root, name string) (*os.Root, error) { return dir.OpenRoot(name) }

// StatFolder is dir.Stat of the folder itself.
func (OS) StatFolder(dir *os.Root) (fs.FileInfo, error) { return dir.Stat(".") }

// OpenFile is dir.OpenFile.
func (OS) OpenFile(dir *os.Root, name string, flag int, perm fs.FileMode) (*os.File, error) {
	return dir.OpenFile(name, flag, perm)
}

// Stat is file.Stat.
func (OS) Stat(file *os.File) (fs.FileInfo, error) { return file.Stat() }
