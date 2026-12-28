package neo4j

import (
	"fmt"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// sudo -A -u neo4j env NEO4J_CONF=/etc/neo4j neo4j-admin database dump neo4j --to-path=/tmp/dumper-neo4j/native && mv /tmp/dumper-neo4j/native/neo4j.dump /tmp/dumper-neo4j/native/dev_neo4j.dump
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "dump"

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	// Neo4j dump command using neo4j-admin
	// Format: neo4j-admin database dump <database-name> --to-path=<path>
	command := fmt.Sprintf(
		"%s database dump %s --to-path=%s",
		data.Database.Options.Source,
		data.Database.Name,
		data.DumpDirRemote,
	)

	command = wrapDocker.Wrapper(command)

	// TODO Need add Neo4j Enterprise hot backup

	// Move the dump file to the desired name
	nameTmpDumpFile := fmt.Sprintf("%s.%s", data.Database.Name, ext)
	pathDumpFile := template.GetFullPath(data.DumpDirRemote, nameTmpDumpFile)
	command += fmt.Sprintf(" && mv %s %s", pathDumpFile, fileName)

	if data.Archive {
		remotePath += ".tar.gz"
		command += fmt.Sprintf(" && gzip -c %s > %s", fileName, remotePath)

		if data.RemoveBackup {
			command += fmt.Sprintf(" && rm %s", fileName)
		}
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}
