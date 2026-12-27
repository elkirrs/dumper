package cassandra_test

import (
	"dumper/internal/command/database/cassandra"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCassandraGenerator_Generate_Variations(t *testing.T) {

	tests := []struct {
		name             string
		config           *cmdCfg.Config
		expectedContains []string
		expectedArchive  string
	}{
		{
			name: "minimal config - full keyspace snapshot",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Name: "testks",
					Options: option.Options{
						Source: "/opt/cassandra/bin/nodetool",
					},
				},
				DumpName:         "dump",
				DumpDirRemote:    "/opt/cassandra/data/data",
				DumpNameTemplate: "dump",
			},
			expectedContains: []string{
				"snapshot -t 'dump' 'testks'",
				"tar -czf 'dump.tar.gz' -C '/opt/cassandra/data/data'",
				`--files-from <(cd '/opt/cassandra/data/data' && find 'testks' -type f -path '*/snapshots/dump/*' -print0)`,
			},
			expectedArchive: "dump.tar.gz",
		},

		{
			name: "include single table",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Name: "metrics",
					Options: option.Options{
						Source:    "nodetool",
						IncTables: []string{"cpu"},
					},
				},
				DumpName:         "table_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "table_dump",
			},
			expectedContains: []string{
				"snapshot -t 'table_dump' --kt-list 'metrics.cpu'",
				`-path 'metrics/cpu-*/snapshots/table_dump/*'`,
			},
			expectedArchive: "table_dump.tar.gz",
		},

		{
			name: "include multiple tables",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Name: "logs",
					Options: option.Options{
						Source:    "nodetool",
						IncTables: []string{"events", "users"},
					},
				},
				DumpName:         "multi",
				DumpDirRemote:    "/backup",
				DumpNameTemplate: "multi",
			},
			expectedContains: []string{
				"--kt-list 'logs.events,logs.users'",
				`-path 'logs/events-*/snapshots/multi/*'`,
				`-path 'logs/users-*/snapshots/multi/*'`,
			},
			expectedArchive: "multi.tar.gz",
		},

		{
			name: "remove snapshot enabled",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Name: "cleanupks",
					Options: option.Options{
						Source: "nodetool",
					},
				},
				DumpName:         "cleanup",
				DumpDirRemote:    "/backup",
				DumpNameTemplate: "cleanup",
				RemoveBackup:     true,
			},
			expectedContains: []string{
				"clearsnapshot -t 'cleanup'",
			},
			expectedArchive: "cleanup.tar.gz",
		},

		{
			name: "custom dump directory respected",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Name: "analytics",
					Options: option.Options{
						Source: "nodetool",
					},
				},
				DumpName:         "analytics_dump",
				DumpDirRemote:    "/mnt/backups",
				DumpNameTemplate: "analytics_dump",
			},
			expectedContains: []string{
				"-C '/mnt/backups'",
			},
			expectedArchive: "analytics_dump.tar.gz",
		},
	}

	gen := cassandra.Generator{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			cmd, err := gen.Generate(tt.config)

			require.NoError(t, err)
			require.NotNil(t, cmd)

			assert.IsType(t, &commandDomain.DBCommand{}, cmd)
			assert.NotEmpty(t, cmd.Command)
			assert.NotEmpty(t, cmd.DumpPath)
			assert.NotContains(t, cmd.Command, "&& cd ")

			for _, fragment := range tt.expectedContains {
				assert.Contains(t, cmd.Command, fragment)
			}

			assert.Equal(t, tt.expectedArchive, cmd.DumpPath)
		})
	}
}

func TestCassandraGenerator_CommandIntegrity(t *testing.T) {

	cfg := &cmdCfg.Config{
		Database: cmdCfg.Database{
			Name: "prod",
			Options: option.Options{
				Source: "/usr/bin/nodetool",
			},
		},
		DumpName:         "prod_backup",
		DumpDirRemote:    "/data",
		DumpNameTemplate: "prod_backup",
	}

	gen := cassandra.Generator{}
	cmd, err := gen.Generate(cfg)
	require.NoError(t, err)
	assert.Contains(t, cmd.Command, "/usr/bin/nodetool snapshot -t 'prod_backup' 'prod'")
	assert.Equal(t, "prod_backup.tar.gz", cmd.DumpPath)
}

func TestCassandraGenerator_ArchiveSelection(t *testing.T) {
	for _, tt := range []struct {
		name   string
		tables []string
		want   []string
		tag    string
	}{
		{name: "whole keyspace", want: []string{"cpu", "memory", "disk"}},
		{name: "single table", tables: []string{"cpu"}, want: []string{"cpu"}},
		{name: "multiple tables", tables: []string{"cpu", "memory"}, want: []string{"cpu", "memory"}},
		{name: "literal pattern characters", tables: []string{"cpu[*]?"}, want: []string{"cpu[*]?"}, tag: "current[*]?'$"},
		{name: "literal snapshot pattern", want: []string{"cpu", "memory", "disk", "cpu[*]?"}, tag: "current[*]?'$"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "data with 'quotes' and [patterns]")
			require.NoError(t, os.Mkdir(dir, 0700))
			tag := tt.tag
			if tag == "" {
				tag = "current"
			}
			allTables := []string{"cpu", "memory", "disk"}
			if tt.tag != "" {
				allTables = append(allTables, "cpu[*]?")
			}
			filenames := []string{"data.db", "file with spaces.db", "file\nwith newline.db", "file*.db"}
			for _, table := range allTables {
				for _, snapshot := range []string{tag, "old"} {
					for _, filename := range filenames {
						file := filepath.Join(dir, "metrics", table+"-123", "snapshots", snapshot, filename)
						require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
						require.NoError(t, os.WriteFile(file, []byte(table), 0600))
					}
				}
			}
			nodetool := filepath.Join(filepath.Dir(dir), "nodetool")
			require.NoError(t, os.WriteFile(nodetool, []byte("#!/bin/sh\nexit 0\n"), 0755))
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{Name: "metrics", Options: option.Options{
					Source: nodetool, IncTables: tt.tables,
				}},
				DumpName: filepath.Join(dir, tag), DumpDirRemote: dir, DumpNameTemplate: tag,
			}
			generated, err := (&cassandra.Generator{}).Generate(cfg)
			require.NoError(t, err)
			command := exec.Command("bash", "-c", generated.Command)
			command.Dir = t.TempDir()
			output, err := command.CombinedOutput()
			require.NoError(t, err, "%s", output)
			extracted := filepath.Join(dir, "extracted")
			require.NoError(t, os.Mkdir(extracted, 0700))
			output, err = exec.Command("tar", "-xzf", generated.DumpPath, "-C", extracted).CombinedOutput()
			require.NoError(t, err, "%s", output)
			var actual []string
			require.NoError(t, filepath.WalkDir(extracted, func(file string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !entry.IsDir() {
					relative, err := filepath.Rel(extracted, file)
					require.NoError(t, err)
					actual = append(actual, filepath.ToSlash(relative))
				}
				return nil
			}))
			var expected []string
			for _, table := range tt.want {
				for _, filename := range filenames {
					expected = append(expected, "metrics/"+table+"-123/snapshots/"+tag+"/"+filename)
				}
			}

			assert.ElementsMatch(t, expected, actual)
		})
	}
}

func TestCassandraGenerator_FindFailure(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.Mkdir(bin, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "nodetool"), []byte("#!/bin/sh\nexit 0\n"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "find"),
		[]byte("#!/bin/sh\nprintf 'metrics/partial.db\\0'\necho 'find failed' >&2\nexit 31\n"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "tar"),
		[]byte("#!/bin/sh\nfor last do :; done\ncat \"$last\" >/dev/null\n"), 0755))
	generated, err := (&cassandra.Generator{}).Generate(&cmdCfg.Config{
		Database: cmdCfg.Database{Name: "metrics", Options: option.Options{Source: "nodetool"}},
		DumpName: filepath.Join(dir, "backup"), DumpDirRemote: dir, DumpNameTemplate: "current",
	})
	require.NoError(t, err)
	command := exec.Command("bash", "-c", generated.Command)
	command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := command.CombinedOutput()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 31, exitErr.ExitCode())
	assert.Contains(t, string(output), "find failed")
	assert.NoFileExists(t, generated.DumpPath)
}
