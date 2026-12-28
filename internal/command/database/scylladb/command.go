package scylladb

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// default command for dumping and archiving ScyllaDB keyspace
// cqlsh 127.0.0.1 9043 --execute "DESC KEYSPACE scylladb_test" \
// --user "cassandra" --password "cassandra" \
// --keyspace "scylladb_test" > db_schema_scylladb_scylladb_test.cql \
// && nodetool snapshot -t scylladb_scylladb_test  scylladb_test  \
// && tar -czf scylladb_scylladb_test.tar.gz db_schema_scylladb_scylladb_test.cql \
// -C /var/lib/scylla/data --files-from <(cd /var/lib/scylla/data \
// && find scylladb_test -type f -path "*/snapshots/scylladb_scylladb_test/*") \
// && nodetool clearsnapshot -t scylladb_scylladb_test scylladb_test \
// && rm db_schema_scylladb_scylladb_test.cql

func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	schemaFile := template.GetFullPath(
		data.DumpDirRemote,
		fmt.Sprintf("db_schema_%s.cql", data.DumpNameTemplate),
	)

	var cmdSchemaArr []string
	var cmdBackup string
	var cmdArchive string
	var backupArr []string
	var archiveArr []string
	var skipErr string

	addOption := func(name, val string) {
		if val != "" {
			cmdSchemaArr = append(cmdSchemaArr, fmt.Sprintf("%s \"%s\"", name, val))
		}
	}

	addOption("--execute", "DESC KEYSPACE "+data.Database.Name)
	addOption("--user", data.Database.User)
	addOption("--password", data.Database.Password)
	addOption("--keyspace", data.Database.Name)

	if *data.Database.Options.SSL && data.Database.Options.SSL != nil {
		cmdSchemaArr = append(cmdSchemaArr, "--ssl")
	}

	host := data.Database.Options.Host
	if host == "" || host == "http://127.0.0.1" {
		host = "127.0.0.1"
	}

	cmdSchema := fmt.Sprintf(
		"cqlsh %s %s %s",
		host,
		data.Database.Port,
		strings.Join(cmdSchemaArr, " "),
	)

	cmdSchema = wrapDocker.Wrapper(cmdSchema)
	cmdSchema += fmt.Sprintf(" > %s", schemaFile)

	archiveName := template.GetFullPath(
		data.DumpDirRemote,
		fmt.Sprintf("%s.tar.gz", data.DumpNameTemplate),
	)
	baseCmd := fmt.Sprintf(
		"%s snapshot -t %s ",
		data.Database.Options.Source,
		data.DumpNameTemplate,
	)

	// skipErr = "2>/dev/null || true"

	if len(data.Database.Options.IncTables) > 0 {
		for _, table := range data.Database.Options.IncTables {
			if strings.TrimSpace(table) == "" {
				continue
			}

			cmd := fmt.Sprintf("%s --table %s %s %s", baseCmd, table, data.Database.Name, skipErr)
			backupArr = append(backupArr, wrapDocker.Wrapper(cmd))
			pathFilter := fmt.Sprintf(`-path "%s/%s-*/snapshots/%s/*"`, data.Database.Name, table, data.DumpNameTemplate)
			archiveArr = append(archiveArr, pathFilter)
		}

		if len(backupArr) > 0 {
			cmdBackup = strings.Join(backupArr, " && ")
		}
		if len(archiveArr) > 0 {
			cmdArchive = fmt.Sprintf(
				"tar -czf %s %s -C %s --files-from <(cd %s && find %s -type f \\( %s \\))",
				archiveName,
				schemaFile,
				data.Database.Options.DataDir,
				data.Database.Options.DataDir,
				data.Database.Name,
				strings.Join(archiveArr, " -o "),
			)
		}
	} else {
		cmdBackup = fmt.Sprintf("%s %s %s", baseCmd, data.Database.Name, skipErr)
		cmdBackup = wrapDocker.Wrapper(cmdBackup)
		cmdArchive = fmt.Sprintf(
			"tar -czf %s %s -C %s --files-from <(cd %s && find %s -type f -path \"*/snapshots/%s/*\")",
			archiveName,
			schemaFile,
			data.Database.Options.DataDir,
			data.Database.Options.DataDir,
			data.Database.Name,
			data.DumpNameTemplate,
		)
	}

	cmdBackup += " && " + cmdArchive

	if data.RemoveBackup {
		removeSnapshot := fmt.Sprintf(
			"%s clearsnapshot -t %s %s",
			data.Database.Options.Source,
			data.DumpNameTemplate,
			data.Database.Name,
		)
		cmdBackup += fmt.Sprintf(
			" && %s && rm %s",
			wrapDocker.Wrapper(removeSnapshot),
			schemaFile,
		)
	}

	cmdBackup = fmt.Sprintf("%s && %s", cmdSchema, cmdBackup)
	return &commandDomain.DBCommand{
		Command:  cmdBackup,
		DumpPath: archiveName,
	}, nil
}
