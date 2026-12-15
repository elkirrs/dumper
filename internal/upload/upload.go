package upload

import (
	"context"
	commandConfig "dumper/internal/domain/command-config"
	storageDomain "dumper/internal/domain/storage"
	"dumper/internal/storage"
	"dumper/pkg/logging"
	"dumper/pkg/utils/progress"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type Upload struct {
	ctx        context.Context
	conn       remoteConnection
	config     *commandConfig.Config
	newStorage func(context.Context, *storageDomain.Config) storageDomain.Uploader
	runCommand func(string) (string, error)
}

type remoteConnection interface {
	storageDomain.RemoteFile
	RunCommand(string) (string, error)
}

func New(
	ctx context.Context,
	conn remoteConnection,
	config *commandConfig.Config,
) *Upload {
	return &Upload{
		ctx:    ctx,
		conn:   conn,
		config: config,
		newStorage: func(ctx context.Context, config *storageDomain.Config) storageDomain.Uploader {
			return storage.NewApp(ctx, config)
		},
		runCommand: func(command string) (string, error) {
			return conn.RunCommand(command)
		},
	}
}

func (u *Upload) Uploading() error {
	logging.L(u.ctx).Info("Downloading dump", logging.StringAttr("name", u.config.DumpName))
	if len(u.config.Storages) == 0 {
		return fmt.Errorf("no storage configured for dump %s", u.config.DumpName)
	}
	if u.config.MaxParallelDownload < 1 {
		return fmt.Errorf("parallel download limit must be at least 1")
	}

	var totalAll int64
	var totalDone atomic.Int64

	totalSize := u.config.FileSize
	dumpDownloadTimeNow := time.Now()
	sem := make(chan struct{}, u.config.MaxParallelDownload)
	totalAll = totalSize * int64(len(u.config.Storages))

	wg := &sync.WaitGroup{}
	errCh := make(chan error, len(u.config.Storages))

	globalProgress := progress.GlobalProgress(totalAll)

	for _, storageItem := range u.config.Storages {
		wg.Add(1)
		go func() {
			defer wg.Done()

			sem <- struct{}{}
			defer func() { <-sem }()

			select {
			case <-u.ctx.Done():
				logging.L(u.ctx).Info("download cancelled by context")
				errCh <- fmt.Errorf("download cancelled for storage %s: %w", storageItem.Type, u.ctx.Err())
				return
			default:
				storageConfig := storageDomain.Config{
					Type:     storageItem.Type,
					DumpName: u.config.DumpName,
					FileSize: totalSize,
					Conn:     u.conn,
					Config:   storageItem,
				}

				ctx := context.WithValue(u.ctx, "globalProgress", globalProgress)
				storageApp := u.newStorage(ctx, &storageConfig)

				if err := storageApp.Save(); err != nil {
					logging.L(u.ctx).Error(
						"Failed to download dump",
						logging.ErrAttr(err),
					)
					errCh <- fmt.Errorf("storage %s failed to download dump %s: %w", storageItem.Type, u.config.DumpName, err)
					return
				}

				dumpDownloadTimeSec := fmt.Sprintf("%.2f sec", time.Since(dumpDownloadTimeNow).Seconds())

				logging.L(u.ctx).Info(
					"The dump was successfully downloaded",
					logging.StringAttr("time", dumpDownloadTimeSec),
					logging.StringAttr("storage", storageItem.Type),
				)
				totalDone.Add(totalSize)
			}
		}()
	}

	wg.Wait()
	close(errCh)

	progress.Progress(totalDone.Load(), totalAll)

	var uploadErrors []error
	for err := range errCh {
		if err != nil {
			fmt.Println(err)
			uploadErrors = append(uploadErrors, err)
		}
	}
	if len(uploadErrors) > 0 {
		return fmt.Errorf("failed to download dump: %w", errors.Join(uploadErrors...))
	}

	for _, file := range u.config.FileRemoveList {
		if !file.IsRemove {
			continue
		}

		logging.L(u.ctx).Info(
			"Removing dump on server",
			logging.StringAttr("file", file.Name),
		)
		fmt.Println("Removing dump from server:", file.Name)
		if msg, err := u.runCommand(fmt.Sprintf("rm -f %s", file.Name)); err != nil {
			logging.L(u.ctx).Error(
				"Failed to remove dump on server",
				logging.StringAttr("file", file.Name),
				logging.StringAttr("msg", msg),
			)
			return fmt.Errorf("failed to delete dump on server: %v", err)
		}
	}

	logging.L(u.ctx).Info("The dump was successfully deleted on server")

	return nil
}
