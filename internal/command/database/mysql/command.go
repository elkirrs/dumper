package mysql

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
)

type Generator struct{}

// mysqldump -h 127.0.0.1 -P 3306 -u myuser -pmypassword --databases mydb > /tmp/dumps/dev_mydb.sql
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "sql"

	host := data.Database.Options.Host
	if host == "" || host == "http://127.0.0.1" {
		host = "127.0.0.1"
	}
	command := fmt.Sprintf(
		"%s -h %s -P %s -u %s -p%s",
		data.Database.Options.Source,
		host,
		data.Database.Port,
		data.Database.User,
		data.Database.Password,
	)

	tables := prepareTables(
		&data.Database.Options,
		data.Database.Name+".",
	)
	if tables != "" {
		command += fmt.Sprintf(" %s %s", data.Database.Name, tables)
	} else {
		command += fmt.Sprintf(" --databases %s", data.Database.Name)
	}

	if data.Archive {
		command += " | gzip"
		ext += ".gz"
	}

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command = wrapDocker.Wrapper(command)

	command = fmt.Sprintf("%s > %s", command, remotePath)

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}

func prepareTables(
	options *option.Options,
	prefix string,
) string {
	if options == nil {
		return ""
	}

	out := make([]string, 0, len(options.IncTables))

	if options.IncTables != nil {
		for _, table := range options.IncTables {
			table = strings.TrimSpace(table)
			if table == "" {
				continue
			}
			out = append(out, table)
		}
	}

	if options.IncTables == nil && options.ExcTables != nil {
		for _, table := range options.ExcTables {
			table = strings.TrimSpace(table)
			if table == "" {
				continue
			}
			out = append(out, "--ignore-table="+prefix+table)
		}
	}

	return strings.Join(out, " ")
}
