package cockroachdb

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// cockroach sql --execute="BACKUP INTO 'nodelocal://1/cockroachdb_test' AS OF SYSTEM TIME '-10s'" --insecure >/dev/null && tar -czf cockroachdb_test.tar.gz -C /var/lib/dumper-test-cockroachdb/native-extern cockroachdb_test && rm -rf /var/lib/dumper-test-cockroachdb/native-extern/cockroachdb_test
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	backupPath := fmt.Sprintf("%s.tar.gz", data.DumpName)

	command := fmt.Sprintf(
		"%s sql --execute=\"%s\" %s >/dev/null",
		data.Database.Options.Source,
		generateBackupSql(data),
		generateOptions(data),
	)

	command = wrapDocker.Wrapper(command)

	command += fmt.Sprintf(
		" && tar -czf %s -C %s %s",
		backupPath,
		data.Database.Options.DataDir,
		data.DumpNameTemplate,
	)

	if data.RemoveBackup {
		command += fmt.Sprintf(
			" && rm -rf %s",
			template.GetFullPath(data.Database.Options.DataDir, data.DumpNameTemplate),
		)
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: backupPath,
	}, nil
}

func generateBackupSql(data *cmdCfg.Config) string {
	sql := "BACKUP"

	fullCluster := data.Database.Options.BackupFullCluster == nil ||
		*data.Database.Options.BackupFullCluster

	if !fullCluster {
		if len(data.Database.Options.IncTables) == 0 {
			sql += " DATABASE " + quoteIdentifier(data.Database.Name)
		} else {
			sql += " " + prepareDatabaseName(data)
		}
	}

	systemTime := "10s"
	if data.Database.Options.SystemTime != "" {
		systemTime = data.Database.Options.SystemTime
	}

	sql += fmt.Sprintf(
		" INTO 'nodelocal://%s/%s' AS OF SYSTEM TIME '-%s'",
		data.Database.Options.Shard,
		data.DumpNameTemplate,
		systemTime,
	)

	return sql
}

func prepareDatabaseName(
	data *cmdCfg.Config,
) string {
	database := quoteIdentifier(data.Database.Name)
	tables := data.Database.Options.IncTables
	if len(tables) == 0 {
		return database
	}

	out := make([]string, 0, len(tables))
	for _, table := range tables {
		if strings.TrimSpace(table) == "" {
			continue
		}
		out = append(out, database+"."+quoteIdentifier(table))
	}
	return strings.Join(out, ", ")
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func generateOptions(data *cmdCfg.Config) string {
	options := data.Database.Options
	args := make([]string, 0, 20)
	addOption := func(name, value string) {
		if value != "" {
			args = append(args, name+`="`+value+`"`)
		}
	}

	addOption("--url", options.Url)
	addOption("--user", data.Database.User)
	if *options.Insecure {
		args = append(args, "--insecure")
	}
	if options.Url == "" {
		if options.Host != "http://127.0.0.1" {
			addOption("--host", options.Host)
		}

		if data.Database.Port != "" &&
			options.Host != "" &&
			options.Host != "http://127.0.0.1" {
			addOption("--port", data.Database.Port)
		}
	}
	addOption("--certs-dir", options.CertsDir)
	addOption("--oauth-issuer", options.OauthIssuer)
	addOption("--oauth-client-id", options.OauthClientId)
	addOption("--oauth-scope", options.OauthScope)
	addOption("--cert-principal-map", options.CertPrincipalMap)

	return " " + strings.Join(args, " ")
}
