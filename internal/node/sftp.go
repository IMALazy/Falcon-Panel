package node

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"

	"falcon-panel/internal/httpx"
)

// SFTPUpgrade turns a request into a raw connection that speaks SFTP. The
// panel has checked the password and the permissions by then.
const SFTPUpgrade = "falcon-sftp"

func serveSFTP(w http.ResponseWriter, r *http.Request, i *instance) error {
	if r.Header.Get("Upgrade") != SFTPUpgrade {
		return httpx.Bad("bad_request")
	}
	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: "+SFTPUpgrade+"\r\n\r\n"); err != nil {
		return nil
	}
	f := &sftpFiles{i, r.URL.Query().Get("write") == "1"}
	s := sftp.NewRequestServer(struct {
		io.Reader
		io.WriteCloser
	}{buf, conn}, sftp.Handlers{FileGet: f, FilePut: f, FileCmd: f, FileList: f})
	s.Serve()
	s.Close()
	return nil
}

// sftpFiles gives one server's folder to an SFTP client. It opens the folder
// anew for each request, so it notices when a restore replaces it.
type sftpFiles struct {
	i     *instance
	write bool
}

func (f *sftpFiles) open(p string, change bool) (*os.Root, string, error) {
	if change && !f.write {
		return nil, "", sftp.ErrSSHFxPermissionDenied
	}
	name, err := rel(p)
	if err != nil {
		return nil, "", sftp.ErrSSHFxPermissionDenied
	}
	root, err := f.i.open(change)
	return root, name, sftpError(err)
}

func sftpError(err error) error {
	var h *httpx.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return sftp.ErrSSHFxNoSuchFile
	case errors.Is(err, fs.ErrPermission), isLocked(err):
		return sftp.ErrSSHFxPermissionDenied
	case errors.As(fileError(err), &h):
		return errors.New(h.Code)
	}
	return sftp.ErrSSHFxFailure
}

func (f *sftpFiles) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	root, name, err := f.open(r.Filepath, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(name)
	return file, sftpError(err)
}

func (f *sftpFiles) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	root, name, err := f.open(r.Filepath, true)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := f.i.fits(1); err != nil {
		return nil, sftpError(err)
	}
	flags := os.O_RDWR
	p := r.Pflags()
	if p.Creat {
		flags |= os.O_CREATE
	}
	if p.Trunc {
		flags |= os.O_TRUNC
	}
	if p.Excl {
		flags |= os.O_EXCL
	}
	file, err := root.OpenFile(name, flags, 0o644)
	return file, sftpError(err)
}

func (f *sftpFiles) Filecmd(r *sftp.Request) error {
	root, name, err := f.open(r.Filepath, true)
	if err != nil {
		return err
	}
	defer root.Close()
	if name == "." && r.Method != "Setstat" {
		return sftp.ErrSSHFxPermissionDenied
	}
	switch r.Method {
	case "Setstat":
		if a := r.Attributes(); r.AttrFlags().Size {
			file, err := root.OpenFile(name, os.O_WRONLY, 0)
			if err != nil {
				return sftpError(err)
			}
			defer file.Close()
			return sftpError(file.Truncate(int64(a.Size)))
		} else if r.AttrFlags().Acmodtime {
			return sftpError(root.Chtimes(name, a.AccessTime(), a.ModTime()))
		}
		return nil // clients set modes after every upload; they do not matter here
	case "Rename", "PosixRename":
		to, err := entry(r.Target)
		if err != nil {
			return sftp.ErrSSHFxPermissionDenied
		}
		if _, err := root.Lstat(to); err == nil && r.Method == "Rename" && !strings.EqualFold(name, to) {
			return errors.New("file_exists")
		}
		return sftpError(root.Rename(name, to))
	case "Rmdir", "Remove":
		return sftpError(root.Remove(name))
	case "Mkdir":
		return sftpError(root.Mkdir(name, 0o755))
	}
	return sftp.ErrSSHFxOpUnsupported // links could lead out of the server
}

type infoList []fs.FileInfo

func (l infoList) ListAt(to []fs.FileInfo, at int64) (int, error) {
	if at >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(to, l[at:])
	if n < len(to) {
		return n, io.EOF
	}
	return n, nil
}

func (f *sftpFiles) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	root, name, err := f.open(r.Filepath, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	switch r.Method {
	case "Stat":
		s, err := root.Stat(name)
		return infoList{s}, sftpError(err)
	case "List":
		dir, err := root.Open(name)
		if err != nil {
			return nil, sftpError(err)
		}
		defer dir.Close()
		found, err := dir.ReadDir(-1)
		if err != nil {
			return nil, sftpError(err)
		}
		out := infoList{}
		for _, d := range found {
			if s, err := root.Stat(path.Join(name, d.Name())); err == nil && !isScratch(d.Name()) {
				out = append(out, s)
			}
		}
		return out, nil
	}
	return nil, sftp.ErrSSHFxOpUnsupported
}
