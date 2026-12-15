package azure

import (
	"context"
	"dumper/internal/domain/storage"
	"dumper/pkg/utils/stream"
	"fmt"
	"path/filepath"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
)

type Azure struct {
	ctx    context.Context
	config *storage.Config
	client *azblob.Client
}

func NewApp(ctx context.Context, config *storage.Config) *Azure {
	return &Azure{
		ctx:    ctx,
		config: config,
	}
}

func (a *Azure) authType() error {

	switch a.config.Config.AuthType {
	case "SharedKey":
		return a.clientSharedKey()
	case "AAD":
		return a.clientADD()
	default:
		return fmt.Errorf("unsupported auth type: %s", a.config.Config.AuthType)
	}
}

func (a *Azure) Save() error {
	blobName := filepath.Base(a.config.DumpName)
	containerName := a.config.Config.Container
	targetPath := blobName

	err := a.authType()
	if err != nil {
		return err
	}

	containerClient := a.client.ServiceClient().NewContainerClient(containerName)
	blobClient := containerClient.NewBlockBlobClient(targetPath)

	stdout, closeSSH, err := a.config.Conn.OpenFile(a.ctx, a.config.DumpName)
	if err != nil {
		return fmt.Errorf("failed to open remote dump: %w", err)
	}
	defer closeSSH()

	pr := stream.PipeReader(a.ctx, stdout, a.config.FileSize)

	_, err = blobClient.UploadStream(a.ctx, pr, &azblob.UploadStreamOptions{
		BlockSize: 32 * 1024,
	})
	if err != nil {
		return fmt.Errorf("failed to upload to azure: %v", err)
	}

	if err := closeSSH(); err != nil {
		return fmt.Errorf("remote file read failed: %w", err)
	}

	fmt.Println("\n[Azure] Upload complete:", targetPath)
	return nil
}

func (a *Azure) clientSharedKey() error {
	cred, err := azblob.NewSharedKeyCredential(
		a.config.Config.Name,
		a.config.Config.SharedKey,
	)
	if err != nil {
		return fmt.Errorf("failed to create shared key credential: %v", err)
	}

	a.client, err = azblob.NewClientWithSharedKeyCredential(
		a.config.Config.Endpoint,
		cred,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to create azure blob client: %v", err)
	}

	return nil
}

func (a *Azure) clientADD() error {
	cred, err := azidentity.NewClientSecretCredential(
		a.config.Config.TenantID,
		a.config.Config.ClientID,
		a.config.Config.ClientSecret,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to create azure credential: %v", err)
	}

	a.client, err = azblob.NewClient(a.config.Config.Endpoint, cred, nil)
	if err != nil {
		return fmt.Errorf("failed to create azure client: %v", err)
	}

	return nil
}
