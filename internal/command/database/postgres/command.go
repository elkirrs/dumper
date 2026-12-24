package postgres

import (
	"fmt"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	commandConfig "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
)

type Generator struct{}

// pg_dump --dbname=postgresql://myuser:mypassword@127.0.0.1:5432/mydb --clean --if-exists --no-owner -Fp | gzip > /tmp/dumps/dev_mydb_2026.12.20_17-10-07.sql.gz /tmp/dumps/dev_mydb_2026.12.20_17-10-07.sql.gz
func (g *Generator) Generate(data *commandConfig.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	formatFlag := "-Fp" // plain SQL
	ext := "sql"

	switch data.Database.Format {
	case "dump":
		formatFlag = "-Fc"
		ext = "dump"
	case "tar":
		formatFlag = "-Ft"
		ext = "tar"
	}

	tables := prepareTables(&data.Database.Options)

	command := fmt.Sprintf(
		"%s --dbname=postgresql://%s:%s@127.0.0.1:%s/%s %s --clean --if-exists --no-owner %s",
		data.Database.Options.Source,
		data.Database.User,
		data.Database.Password,
		data.Database.Port,
		data.Database.Name,
		tables,
		formatFlag,
	)

	if data.Archive && formatFlag == "-Fp" { // gzip only for plain
		command += " | gzip"
		ext += ".gz"
	}

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command = wrapDocker.Wrapper(command)

	command += fmt.Sprintf(" > %s", remotePath)

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}

func prepareTables(
	options *option.Options,
) string {
	out := ""

	if options.IncTables != nil {
		for _, table := range options.IncTables {
			out += fmt.Sprintf(" %s%s%s", "--table=", "public.", table)
		}
	}

	if options.IncTables == nil && options.ExcTables != nil {
		for _, table := range options.ExcTables {
			out += fmt.Sprintf(" %s%s%s", "--exclude-table=", "public.", table)
		}
	}

	return out
}
