package firebird

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// gbak -b localhost/3050:/var/lib/firebird/data/dumper.fdb /tmp/dumps/dev_firebird_native.fbk -user SYSDBA -password change_me /tmp/dumps/dev_firebird_native.fbk
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "fbk"

	options := make([]string, 0, 20)
	addOption := func(key, value string) {
		if value != "" {
			options = append(options, fmt.Sprintf("%s %s", key, value))
		}
	}
	backupPath := fmt.Sprintf("%s.%s", data.DumpName, ext)
	backupFilePath := backupPath

	command := fmt.Sprintf("%s -b", data.Database.Options.Source)

	if data.Database.Options.SkipGarbage {
		options = append(options, "-g")
	}

	if data.Database.Options.SkipIssue {
		options = append(options, "-ignore")
	}

	if data.Database.Options.FastAndStable {
		addOption("-se service_mgr", data.Database.Options.Path)
	} else {
		fileSource := fmt.Sprintf("%s/%s:/%s", "localhost", data.Database.Port, data.Database.Options.Path)
		fileSource = template.GetFullPath(fileSource)
		command += fmt.Sprintf(" %s", fileSource)
	}

	addOption("-user", data.Database.User)
	addOption("-password", data.Database.Password)
	command += fmt.Sprintf(" %s %s", backupFilePath, strings.Join(options, " "))

	command = wrapDocker.Wrapper(command)

	if data.Archive {
		originFileName := fmt.Sprintf("%s.%s", data.DumpNameTemplate, ext)
		backupFilePath = fmt.Sprintf("%s.tar.gz", data.DumpName)
		command += fmt.Sprintf(
			" && tar -czf %s -C %s %s",
			backupFilePath,
			data.DumpDirRemote,
			originFileName,
		)

		if data.RemoveBackup {
			command += fmt.Sprintf(" && rm -rf %s", backupPath)
		}
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: backupFilePath,
	}, nil
}
