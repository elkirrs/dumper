package mariadb

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
)

type Generator struct{}

// mariadb-dump -umyuser -pchange_me -h127.0.0.1 -P3306 mydb > /tmp/dumps/dev_vm-1_srv_mydb.sql
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "sql"

	host := data.Database.Options.Host
	if host == "" || host == "http://127.0.0.1" {
		host = "127.0.0.1"
	}

	command := fmt.Sprintf(
		"%s -u%s -p%s -h%s -P%s %s",
		data.Database.Options.Source,
		data.Database.User,
		data.Database.Password,
		host,
		data.Database.Port,
		data.Database.Name,
	)

	tables := prepareTables(
		&data.Database.Options,
		data.Database.Name+".",
	)

	if tables != "" {
		command = fmt.Sprintf("%s %s", command, tables)
	}

	if data.Archive {
		command += " | gzip"
		ext += ".gz"
	}

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	command = wrapDocker.Wrapper(command)

	command += " > " + remotePath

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
