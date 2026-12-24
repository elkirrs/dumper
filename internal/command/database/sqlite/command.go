package sqlite

import (
	"fmt"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
)

type Generator struct{}

// sqlite3 /tmp/dumper-test/sqlite/native.db .dump > /tmp/dumps/dev_sqlite_native.sql
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "sql"

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command := fmt.Sprintf(
		"%s %s .dump",
		data.Database.Options.Source,
		data.Database.Options.Path,
	)

	command = wrapDocker.Wrapper(command)

	if data.Archive {
		remotePath += ".gz"
		command += fmt.Sprintf(" | gzip > %s", remotePath)
	} else {
		command += fmt.Sprintf(" > %s", remotePath)
	}

	if data.DumpLocation == "server" {
		return &commandDomain.DBCommand{
			Command:  command,
			DumpPath: remotePath,
		}, nil
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}
