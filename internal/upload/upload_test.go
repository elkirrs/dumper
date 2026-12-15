package upload

import (
	"context"
	"errors"
	"strings"
	"testing"

	backupDomain "dumper/internal/domain/backup"
	commandConfig "dumper/internal/domain/command-config"
	configStorage "dumper/internal/domain/config/storage"
	storageDomain "dumper/internal/domain/storage"
)

type uploaderFunc func() error

func (f uploaderFunc) Save() error {
	return f()
}

func newTestUpload(storageErrors map[string]error) (*Upload, *[]string) {
	commands := []string{}
	config := &commandConfig.Config{
		DumpName:            "dump.sql",
		FileSize:            10,
		MaxParallelDownload: 2,
		Storages: map[string]configStorage.Storage{
			"primary":   {Type: "primary"},
			"secondary": {Type: "secondary"},
		},
		FileRemoveList: []backupDomain.FileRemoveList{
			{Name: "dump.sql", IsRemove: true},
		},
	}

	return &Upload{
		ctx:    context.Background(),
		config: config,
		newStorage: func(_ context.Context, storageConfig *storageDomain.Config) storageDomain.Uploader {
			return uploaderFunc(func() error {
				return storageErrors[storageConfig.Type]
			})
		},
		runCommand: func(command string) (string, error) {
			commands = append(commands, command)
			return "", nil
		},
	}, &commands
}

func TestUploadingKeepsRemoteDumpWhenAnyStorageFails(t *testing.T) {
	upload, commands := newTestUpload(map[string]error{
		"secondary": errors.New("storage unavailable"),
	})

	err := upload.Uploading()
	if err == nil {
		t.Fatal("expected an error when one storage fails")
	}
	if !strings.Contains(err.Error(), "storage unavailable") {
		t.Fatalf("expected underlying storage error, got %v", err)
	}
	if !strings.Contains(err.Error(), "secondary") {
		t.Fatalf("expected failed storage name in error, got %v", err)
	}
	if len(*commands) != 0 {
		t.Fatalf("expected remote dump to be preserved, got commands %v", *commands)
	}
}

func TestUploadingKeepsRemoteDumpWhenContextIsCanceled(t *testing.T) {
	upload, commands := newTestUpload(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	upload.ctx = ctx

	err := upload.Uploading()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
	if len(*commands) != 0 {
		t.Fatalf("expected remote dump to be preserved, got commands %v", *commands)
	}
}

func TestUploadingRemovesRemoteDumpAfterAllStoragesSucceed(t *testing.T) {
	upload, commands := newTestUpload(nil)

	if err := upload.Uploading(); err != nil {
		t.Fatalf("expected successful upload, got %v", err)
	}
	if len(*commands) != 1 || (*commands)[0] != "rm -f dump.sql" {
		t.Fatalf("expected one remote dump removal command, got %v", *commands)
	}
}
