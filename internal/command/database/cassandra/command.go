package cassandra

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
)

type Generator struct{}

// nodetool snapshot -t 'dev_vm-2_srv_dumper_test' 'dumper_test' && (tar -czf '/var/lib/cassandra/data/dev_vm-2_srv_dumper_test.tar.gz' -C '/var/lib/cassandra/data' --null --files-from <(cd '/var/lib/cassandra/data' && find 'dumper_test' -type f -path '*/snapshots/dev_vm-2_srv_dumper_test/*' -print0); archive_status=$?; wait "$!"; find_status=$?; [ "$find_status" -eq 0 ] || exit "$find_status"; exit "$archive_status") && nodetool clearsnapshot -t 'dev_vm-2_srv_dumper_test'
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := ".tar.gz"

	command := fmt.Sprintf(
		"%s snapshot -t %s",
		data.Database.Options.Source,
		quoteShell(data.DumpNameTemplate),
	)

	archiveName := fmt.Sprintf("%s%s", data.DumpName, ext)

	preparedTables, preparedArchive := prepare(data, archiveName)
	if preparedTables != "" {
		command += fmt.Sprintf(" %s", preparedTables)
	} else {
		command += fmt.Sprintf(" %s", quoteShell(data.Database.Name))
	}

	command = wrapDocker.Wrapper(command)

	command += fmt.Sprintf(
		" && %s",
		preparedArchive,
	)

	if data.RemoveBackup {
		commandClear := fmt.Sprintf(
			"%s clearsnapshot -t %s",
			data.Database.Options.Source,
			quoteShell(data.DumpNameTemplate),
		)
		commandClear = wrapDocker.Wrapper(commandClear)
		command += fmt.Sprintf(" && %s", commandClear)
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: archiveName,
	}, nil
}

func prepare(
	data *cmdCfg.Config,
	archiveName string,
) (string, string) {
	var tablesArr, archiveArr []string
	for _, table := range data.Database.Options.IncTables {
		tablesArr = append(tablesArr, fmt.Sprintf("%s.%s", data.Database.Name, table))
		archiveArr = append(archiveArr, fmt.Sprintf(
			"-path %s",
			quoteShell(escapeGlob(data.Database.Name)+"/"+escapeGlob(table)+"-*/snapshots/"+escapeGlob(data.DumpNameTemplate)+"/*"),
		))
	}

	tables := ""
	filter := "-path " + quoteShell("*/snapshots/"+escapeGlob(data.DumpNameTemplate)+"/*")
	if len(tablesArr) > 0 {
		tables = "--kt-list " + quoteShell(strings.Join(tablesArr, ","))
		filter = fmt.Sprintf("\\( %s \\)", strings.Join(archiveArr, " -o "))
	}
	archive := fmt.Sprintf(
		"(tar -czf %s -C %s --null --files-from <(cd %s && find %s -type f %s -print0); "+
			"archive_status=$?; wait \"$!\"; find_status=$?; "+
			"[ \"$find_status\" -eq 0 ] || exit \"$find_status\"; exit \"$archive_status\")",
		quoteShell(archiveName), quoteShell(data.DumpDirRemote), quoteShell(data.DumpDirRemote),
		quoteShell(data.Database.Name), filter,
	)

	return tables, archive
}

func quoteShell(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func escapeGlob(value string) string {
	return strings.NewReplacer(
		"\\", "\\\\", "*", "\\*", "?", "\\?", "[", "\\[", "]", "\\]",
	).Replace(value)
}
