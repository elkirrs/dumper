package scylladb_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dumper/internal/command/database/scylladb"
	cmdCfg "dumper/internal/domain/command-config"
	configDocker "dumper/internal/domain/config/docker"
	"dumper/internal/domain/config/option"

	"github.com/stretchr/testify/require"
)

func TestGenerateSnapshotArchive(t *testing.T) {
	tests := []struct {
		name       string
		tables     []string
		remove     bool
		wantTables []string
		wantCalls  []string
	}{
		{
			name:       "entire keyspace",
			wantTables: []string{"cpu", "events", "users"},
			wantCalls:  []string{"snapshot -t backup_tag scylladb_test"},
		},
		{
			name:       "selected tables and cleanup",
			tables:     []string{"cpu", "users"},
			remove:     true,
			wantTables: []string{"cpu", "users"},
			wantCalls: []string{
				"snapshot -t backup_tag --table cpu scylladb_test",
				"snapshot -t backup_tag --table users scylladb_test",
				"clearsnapshot -t backup_tag scylladb_test",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, root, logPath := newFixture(t)
			cfg.Database.Options.IncTables = tt.tables
			cfg.RemoveBackup = tt.remove

			command, err := (&scylladb.Generator{}).Generate(cfg)
			require.NoError(t, err)
			require.Equal(t, filepath.Join(cfg.DumpDirRemote, "backup_tag.tar.gz"), command.DumpPath)

			output, err := runCommand(t, command.Command, root, logPath, false)
			require.NoError(t, err, output)
			log, err := os.ReadFile(logPath)
			require.NoError(t, err)
			require.Equal(t, strings.Join(tt.wantCalls, "\n")+"\n", string(log))
			schemaCalls, err := os.ReadFile(logPath + ".cql")
			require.NoError(t, err)
			require.Equal(t, "127.0.0.1\n9043\n--execute\nDESC KEYSPACE scylladb_test\n--keyspace\nscylladb_test\n", string(schemaCalls))

			fileList, err := os.ReadFile(logPath + ".files")
			require.NoError(t, err)
			var expected []string
			for _, table := range tt.wantTables {
				path := filepath.ToSlash(filepath.Join("scylladb_test", table+"-123", "snapshots", "backup_tag", "data.db"))
				expected = append(expected, path)
			}
			actual := strings.Fields(string(fileList))
			require.ElementsMatch(t, expected, actual)
			schema, err := os.ReadFile(logPath + ".schema")
			require.NoError(t, err)
			require.Equal(t, "CREATE KEYSPACE scylladb_test;\n", string(schema))
			require.FileExists(t, command.DumpPath)
		})
	}
}

func TestGenerateStopsWhenSnapshotFails(t *testing.T) {
	cfg, root, logPath := newFixture(t)
	cfg.RemoveBackup = true
	command, err := (&scylladb.Generator{}).Generate(cfg)
	require.NoError(t, err)

	output, err := runCommand(t, command.Command, root, logPath, true)
	require.Error(t, err, output)
	require.NoFileExists(t, command.DumpPath)
	log, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "snapshot -t backup_tag scylladb_test\n", string(log))
	schemaCalls, err := os.ReadFile(logPath + ".cql")
	require.NoError(t, err)
	require.Contains(t, string(schemaCalls), "DESC KEYSPACE scylladb_test")
}

func TestGenerateUsesDockerForSchemaAndSnapshots(t *testing.T) {
	cfg, root, logPath := newFixture(t)
	enabled := true
	cfg.Database.Docker = configDocker.Docker{
		Enabled: &enabled,
		Command: "docker exec -T scylladb",
		Execute: "bash -c",
	}

	docker := filepath.Join(root, "docker")
	dockerScript := `#!/bin/sh
printf '%s\n' "$*" >> "$SCYLLA_TEST_LOG.docker"
for arg do command=$arg; done
exec bash -c "$command"
`
	require.NoError(t, os.WriteFile(docker, []byte(dockerScript), 0755))

	command, err := (&scylladb.Generator{}).Generate(cfg)
	require.NoError(t, err)
	output, err := runCommand(t, command.Command, root, logPath, false)
	require.NoError(t, err, output)

	calls, err := os.ReadFile(logPath + ".docker")
	require.NoError(t, err)
	require.Contains(t, string(calls), "cqlsh 127.0.0.1")
	require.Contains(t, string(calls), "nodetool snapshot")
	require.FileExists(t, filepath.Join(cfg.DumpDirRemote, "backup_tag.tar.gz"))
}

func newFixture(t *testing.T) (*cmdCfg.Config, string, string) {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	dumpDir := filepath.Join(root, "dumps")
	require.NoError(t, os.MkdirAll(dumpDir, 0755))

	for _, table := range []string{"cpu", "events", "users"} {
		for _, tag := range []string{"backup_tag", "old_snapshot"} {
			dir := filepath.Join(dataDir, "scylladb_test", table+"-123", "snapshots", tag)
			require.NoError(t, os.MkdirAll(dir, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "data.db"), []byte(table), 0644))
		}
	}

	nodetool := filepath.Join(root, "nodetool")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$SCYLLA_TEST_LOG"
if [ "${SCYLLA_TEST_FAIL:-}" = 1 ] && [ "$1" = snapshot ]; then
	exit 1
fi
`
	require.NoError(t, os.WriteFile(nodetool, []byte(script), 0755))
	cqlsh := filepath.Join(root, "cqlsh")
	cqlshScript := `#!/bin/sh
printf '%s\n' "$@" >> "$SCYLLA_TEST_LOG.cql"
printf 'CREATE KEYSPACE scylladb_test;\n'
`
	require.NoError(t, os.WriteFile(cqlsh, []byte(cqlshScript), 0755))
	cfg := &cmdCfg.Config{
		Database: cmdCfg.Database{
			Name: "scylladb_test",
			Port: "9043",
			Options: option.Options{
				Source:  nodetool,
				DataDir: dataDir,
				SSL:     new(bool),
			},
		},
		DumpNameTemplate: "backup_tag",
		DumpDirRemote:    dumpDir,
	}
	return cfg, root, filepath.Join(root, "nodetool.log")
}

func runCommand(t *testing.T, command, root, logPath string, fail bool) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "-c", tarFunction+command)
	cmd.Env = append(os.Environ(), "SCYLLA_TEST_LOG="+logPath, "COPYFILE_DISABLE=1",
		"PATH="+root+string(os.PathListSeparator)+os.Getenv("PATH"))
	if fail {
		cmd.Env = append(cmd.Env, "SCYLLA_TEST_FAIL=1")
	}
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	return string(output), err
}

const tarFunction = `tar() {
	local archive='' files=''
	while (($#)); do
		case $1 in
			-czf) archive=$2; shift 2 ;;
			--files-from) files=$2; shift 2 ;;
			-C) shift 2 ;;
			*.cql) cat "$1" > "$SCYLLA_TEST_LOG.schema"; shift ;;
			*) shift ;;
		esac
	done
	cat "$files" > "$SCYLLA_TEST_LOG.files" || return 1
	: > "$archive"
}
`
