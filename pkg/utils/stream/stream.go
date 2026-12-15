package stream

import (
	"context"
	"dumper/pkg/utils/progress"
	"fmt"
	"io"
	"path/filepath"
)

func PipeReader(
	ctx context.Context,
	stdout io.Reader,
	fileSize int64,
) *io.PipeReader {
	pr, pw := io.Pipe()

	go func() {
		defer pw.Close()

		buf := make([]byte, 32*1024)
		var uploaded int64

		for {
			if err := ctx.Err(); err != nil {
				_ = pw.CloseWithError(fmt.Errorf("upload cancelled: %w", err))
				return
			}

			n, err := stdout.Read(buf)
			if n > 0 {
				uploaded += int64(n)

				if gp, ok := ctx.Value("globalProgress").(*progress.GlobProgress); ok {
					gp.Add(int64(n))
				} else {
					progress.Progress(uploaded, fileSize)
				}

				if _, writeErr := pw.Write(buf[:n]); writeErr != nil {
					return
				}
			}

			if err == io.EOF {
				_ = pw.Close()
				return
			}
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
		}
	}()

	return pr
}

type RemoteFileOpener interface {
	OpenFile(context.Context, string) (io.ReadCloser, func() error, error)
}

func SSHStreamer(
	ctx context.Context,
	conn RemoteFileOpener,
	dumpName string,
	fileSize int64,
) (*io.PipeReader, func() error, error) {
	stdout, closeSSH, err := conn.OpenFile(ctx, dumpName)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open remote dump: %w", err)
	}

	pr := PipeReader(ctx, stdout, fileSize)
	return pr, closeSSH, nil
}

func TargetPath(dir, dumpName string) string {
	return filepath.Join(dir, filepath.Base(dumpName))
}
