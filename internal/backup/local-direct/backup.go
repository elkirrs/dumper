package local_direct

import (
	"context"
	"dumper/internal/connect"
	commandConfig "dumper/internal/domain/command-config"
	"fmt"
)

type BackupServer struct {
	ctx    context.Context
	conn   *connect.Connect
	config *commandConfig.Config
}

func NewApp(
	ctx context.Context,
	conn *connect.Connect,
	config *commandConfig.Config,
) *BackupServer {
	return &BackupServer{
		ctx:    ctx,
		conn:   conn,
		config: config,
	}
}

func (b *BackupServer) Run() error {
	return fmt.Errorf("unsupported backup dump location: local-direct")
}
