package db2

import (
	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	commandConfig "dumper/internal/domain/command-config"
	"fmt"
)

type Generator struct{}

func (g *Generator) Generate(data *commandConfig.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	backupPath := fmt.Sprintf("%s", data.DumpName)
	dirToCreateDump := data.DumpName

	var backupMode string

	if data.Database.Options.BackupMode == "online" {
		backupMode = " online"
	}

	command := fmt.Sprintf(
		"%s backup database %s%s to %s",
		data.Database.Options.Source,
		data.Database.Name,
		backupMode,
		backupPath,
	)

	command = wrapDocker.Wrapper(command)

	command = fmt.Sprintf("mkdir -p %s && %s", dirToCreateDump, command)
	archivePath := backupPath + ".tar.gz"

	command += fmt.Sprintf(" && tar -czf %s -C %s %s",
		archivePath,
		data.DumpDirRemote,
		data.DumpNameTemplate,
	)

	if data.RemoveBackup {
		command += fmt.Sprintf(" && rm -rf %s", backupPath)
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: archivePath,
	}, nil
}
