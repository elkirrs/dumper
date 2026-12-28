package mssql

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
)

type Generator struct{}

func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	var baseCmd *commandDomain.DBCommand

	switch data.Database.Format {
	case "bac":
		baseCmd = genFormatBak(data)
	case "bacpac":
		baseCmd = genFormatBacpac(data)
	default:
		return nil, fmt.Errorf("unsupported database format: %s", data.Database.Format)
	}

	if data.Archive {
		baseCmd.Command = fmt.Sprintf(
			"%s && tar -czf %s.tar.gz %s",
			baseCmd.Command, baseCmd.DumpPath, baseCmd.DumpPath,
		)
		baseCmd.DumpPath += ".tar.gz"
	}

	baseCmd.Command = wrapDocker.Wrapper(baseCmd.Command)

	return baseCmd, nil
}

func genFormatBak(
	data *cmdCfg.Config,
) *commandDomain.DBCommand {
	ext := "bak"
	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command := fmt.Sprintf(
		"%s -S %s -C -b -U %s -P %s -Q \"BACKUP DATABASE [%s] TO DISK=\\\"%s\\\" WITH FORMAT, INIT\"",
		data.Database.Options.Source,
		serverAddress(data.Database.Port),
		data.Database.User,
		data.Database.Password,
		data.Database.Name,
		remotePath,
	)

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}
}

func genFormatBacpac(
	data *cmdCfg.Config,
) *commandDomain.DBCommand {
	ext := "bacpac"
	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command := fmt.Sprintf(
		"%s /Action:Export /SourceServerName:%s /SourceDatabaseName:%s /SourceUser:%s /SourcePassword:%s /TargetFile:%s",
		data.Database.Options.Source,
		serverAddress(data.Database.Port),
		data.Database.Name,
		data.Database.User,
		data.Database.Password,
		remotePath,
	)

	tables := prepareTables(&data.Database.Options)

	if tables != "" {
		command = fmt.Sprintf("%s %s", command, tables)
	}

	if !*data.Database.Options.SSL {
		command += " /SourceTrustServerCertificate:True"
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}
}

func serverAddress(port string) string {
	if port == "" {
		return "localhost"
	}
	return "localhost," + port
}

func prepareTables(
	options *option.Options,
) string {
	out := make([]string, 0)

	if options.IncTables != nil {
		for _, table := range options.IncTables {
			if table == "" {
				continue
			}
			out = append(out, fmt.Sprintf(" /p:TableData=\"dbo.%s\"", table))
		}
	}

	return strings.Join(out, "")
}
