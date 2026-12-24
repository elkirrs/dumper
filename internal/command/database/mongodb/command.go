package mongodb

import (
	"fmt"
	"net/url"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// mongodump --uri "mongodb://myuser:change_me@127.0.0.1:27017/?authSource=admin" --db mydb --out ./tmp && tar -czf /tmp/dumps/dev_mydb.tar.gz -С ./tmp mydb
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := ""
	formatFlag := ""
	removeDataDir := false

	switch data.Database.Format {
	case "archive":
		formatFlag = "--archive"
	}

	host := data.Database.Options.Host
	if host == "" || host == "http://127.0.0.1" {
		host = "127.0.0.1"
	}

	uri := fmt.Sprintf(
		"mongodb://%s@%s:%s/",
		url.UserPassword(data.Database.User, data.Database.Password).String(),
		host,
		data.Database.Port,
	)

	params := ""
	if data.Database.Options.AuthSource != "" {
		params += fmt.Sprintf("authSource=%s", url.QueryEscape(data.Database.Options.AuthSource))
	}

	if *data.Database.Options.SSL {
		if len(params) > 0 {
			params += "&"
		}
		params += fmt.Sprintf("ssl=%t", *data.Database.Options.SSL)
	}

	if len(params) > 0 {
		uri += "?" + params
	}

	command := fmt.Sprintf(
		"%s --uri \"%s\" --db %s",
		data.Database.Options.Source,
		uri,
		data.Database.Name,
	)

	tables := prepareTables(&data.Database.Options)
	if tables != "" {
		command = fmt.Sprintf("%s %s", command, tables)
	}

	if data.Archive {
		if formatFlag == "--archive" {
			ext = "gz"
			command = fmt.Sprintf("%s --archive=%s.%s --gzip", command, template.GetFullPath(data.DumpDirRemote, data.DumpNameTemplate), ext)
			command = wrapDocker.Wrapper(command)
		} else {
			command = fmt.Sprintf("%s --out %s", command, data.Database.Options.DataDir)
			command = wrapDocker.Wrapper(command)
			archiveCommand := fmt.Sprintf(
				" && tar -czf %s.tar.gz -C %s %s",
				template.GetFullPath(data.DumpDirRemote, data.DumpNameTemplate),
				data.Database.Options.DataDir,
				data.Database.Name,
			)
			command += archiveCommand
			ext = "tar.gz"
			removeDataDir = true
		}
	} else {
		if formatFlag == "--archive" {
			ext = "archive"
			command = fmt.Sprintf("%s --archive=%s.%s", command, template.GetFullPath(data.DumpDirRemote, data.DumpNameTemplate), ext)
		} else {
			ext = "tar.gz"
			command = fmt.Sprintf("%s --out %s", command, data.Database.Options.DataDir)
			command = wrapDocker.Wrapper(command)
			archiveCommand := fmt.Sprintf(
				" && tar -czf %s.tar.gz -C %s %s",
				template.GetFullPath(data.DumpDirRemote, data.DumpNameTemplate),
				data.Database.Options.DataDir,
				data.Database.Name,
			)
			command += archiveCommand
			removeDataDir = true
		}
	}

	if data.RemoveBackup && removeDataDir {
		removePath := template.GetFullPath(data.Database.Options.DataDir, data.Database.Name)
		escapedPath := strings.ReplaceAll(removePath, "'", "'\\''")
		command += fmt.Sprintf(" && rm -rf -- '%s'", escapedPath)
	}

	fileName := fmt.Sprintf("%s.%s", template.GetFullPath(data.DumpDirRemote, data.DumpNameTemplate), ext)
	remotePath := fmt.Sprintf("%s", fileName)

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}

func prepareTables(
	options *option.Options,
) string {
	if options == nil {
		return ""
	}

	out := make([]string, 0)

	if options.IncTables != nil {
		for _, table := range options.IncTables {
			table = strings.TrimSpace(table)
			if table == "" {
				continue
			}
			out = append(out, "--collection "+table)
		}
	} else {
		for _, table := range options.ExcTables {
			table = strings.TrimSpace(table)
			if table == "" {
				continue
			}
			out = append(out, "--excludeCollection "+table)
		}
	}

	return strings.Join(out, " ")
}
