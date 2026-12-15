package storage

import (
	"context"
	"dumper/internal/domain/config/storage"
	"fmt"
	"io"
)

type RemoteFile interface {
	OpenFile(context.Context, string) (io.ReadCloser, func() error, error)
}

type Config struct {
	Type     string
	DumpName string
	FileSize int64
	Conn     RemoteFile
	Config   storage.Storage
}

type Uploader interface {
	Save() error
}

type UploadError struct {
	Backend string
	Err     error
}

func (e *UploadError) Error() string {
	return fmt.Sprintf("[%s] upload failed: %v", e.Backend, e.Err)
}
