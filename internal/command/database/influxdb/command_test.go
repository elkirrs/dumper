package influxdb_test

import (
	"dumper/internal/command/database/influxdb"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInfluxDB2Generator_Generate_Variations(t *testing.T) {
	tests := []struct {
		name             string
		config           *cmdCfg.Config
		expectedContains []string
		expectedArchive  string
	}{
		{
			name: "2.x minimal config",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						SkipVerify: boolPtr(false),
					},
				},
				DumpName:         "dump",
				DumpDirRemote:    "/tmp",
				DumpNameTemplate: "dump",
			},
			expectedContains: []string{
				"influx backup",
				"--host localhost:8086",
				"--token token",
				"dump",
				"tar -czf dump.tar.gz",
			},
			expectedArchive: "dump.tar.gz",
		},
		{
			name: "2.x with bucket",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						Bucket:     "metrics",
						SkipVerify: boolPtr(false),
					},
				},
				DumpName:         "bucket_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "bucket_dump",
			},
			expectedContains: []string{
				"--bucket metrics",
			},
			expectedArchive: "bucket_dump.tar.gz",
		},
		{
			name: "2.x with bucket-id",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						BucketId:   "bucket-id-123",
						SkipVerify: boolPtr(false),
					},
				},
				DumpName:         "bucket_id_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "bucket_id_dump",
			},
			expectedContains: []string{
				"--bucket-id bucket-id-123",
			},
			expectedArchive: "bucket_id_dump.tar.gz",
		},
		{
			name: "2.x with org",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:      "2.x",
						Source:       "influx",
						Host:         "localhost",
						Organization: "my-org",
						SkipVerify:   boolPtr(false),
					},
				},
				DumpName:         "org_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "org_dump",
			},
			expectedContains: []string{
				"--org my-org",
			},
			expectedArchive: "org_dump.tar.gz",
		},
		{
			name: "2.x with org-id",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:        "2.x",
						Source:         "influx",
						Host:           "localhost",
						OrganizationId: "org-id-999",
						SkipVerify:     boolPtr(false),
					},
				},
				DumpName:         "org_id_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "org_id_dump",
			},
			expectedContains: []string{
				"--org-id org-id-999",
			},
			expectedArchive: "org_id_dump.tar.gz",
		},
		{
			name: "2.x with start and end time",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						Start:      "2023-01-01T00:00:00Z",
						End:        "2023-01-31T23:59:59Z",
						SkipVerify: boolPtr(false),
					},
				},
				DumpName:         "timerange",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "timerange",
			},
			expectedContains: []string{
				"--start 2023-01-01T00:00:00Z",
				"--end 2023-01-31T23:59:59Z",
			},
			expectedArchive: "timerange.tar.gz",
		},
		{
			name: "2.x with filter",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						Filter:     `_measurement="cpu"`,
						SkipVerify: boolPtr(false),
					},
				},
				DumpName:         "filter_dump",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "filter_dump",
			},
			expectedContains: []string{
				`--filter _measurement="cpu"`,
			},
			expectedArchive: "filter_dump.tar.gz",
		},
		{
			name: "2.x with skip-verify and remove backup",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:  "8086",
					Token: "token",
					Options: option.Options{
						Version:    "2.x",
						Source:     "influx",
						Host:       "localhost",
						SkipVerify: boolPtr(true),
					},
				},
				DumpName:         "cleanup",
				DumpDirRemote:    "/data",
				DumpNameTemplate: "cleanup",
				RemoveBackup:     true,
			},
			expectedContains: []string{
				"--skip-verify",
				"rm -rf cleanup",
			},
			expectedArchive: "cleanup.tar.gz",
		},
		{
			name: "3.x full filesystem backup",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Options: option.Options{
						Version:       "3.x",
						DataDir:       "/var/lib/influxdb3",
						ClusterId:     "cluster",
						CompactorNode: "node-1",
					},
				},
				DumpName:         "backup3x",
				DumpDirRemote:    "/backups",
				DumpNameTemplate: "backup3x",
			},
			expectedContains: []string{
				"cp -r",
				"snapshots",
				"dbs",
				"wal",
				"catalog",
				"_catalog_checkpoint",
				"enterprise",
				"tar -czf 'backup3x.tar.gz'",
			},
			expectedArchive: "backup3x.tar.gz",
		},
	}

	gen := influxdb.Generator{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := gen.Generate(tt.config)

			require.NoError(t, err)
			require.NotNil(t, cmd)

			assert.IsType(t, &commandDomain.DBCommand{}, cmd)
			assert.NotEmpty(t, cmd.Command)
			assert.NotEmpty(t, cmd.DumpPath)

			for _, fragment := range tt.expectedContains {
				assert.Contains(t, cmd.Command, fragment)
			}

			assert.Equal(t, tt.expectedArchive, cmd.DumpPath)
		})
	}
}

func TestInfluxDB2Generator_CommandIntegrity_2x(t *testing.T) {
	cfg := &cmdCfg.Config{
		Database: cmdCfg.Database{
			Port:  "8086",
			Token: "secure",
			Options: option.Options{
				Version:    "2.x",
				Source:     "influx",
				Host:       "localhost",
				SkipVerify: boolPtr(false),
			},
		},
		DumpName:         "integrity",
		DumpDirRemote:    "/tmp",
		DumpNameTemplate: "integrity",
	}

	gen := influxdb.Generator{}
	cmd, err := gen.Generate(cfg)

	require.NoError(t, err)

	assert.Contains(
		t,
		cmd.Command,
		"influx backup --host localhost:8086 --token secure",
	)
	assert.Equal(t, "integrity.tar.gz", cmd.DumpPath)
}

func TestInfluxDB2Generator_CommandFailures(t *testing.T) {
	tests := []struct {
		name        string
		failingTool string
		exitCode    int
		archive     bool
		backup      bool
	}{
		{name: "success"},
		{name: "backup failure", failingTool: "influx", exitCode: 31},
		{name: "archive failure", failingTool: "tar", exitCode: 32, backup: true},
		{name: "cleanup failure", failingTool: "rm", exitCode: 33, archive: true, backup: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			require.NoError(t, os.Mkdir(bin, 0755))
			influx := "#!/bin/sh\nfor last do :; done\nmkdir -p \"$last\" && printf data > \"$last/data\"\n"
			if tt.failingTool == "influx" {
				influx = "#!/bin/sh\necho 'influx failed' >&2\nexit 31\n"
			}
			require.NoError(t, os.WriteFile(filepath.Join(bin, "influx"), []byte(influx), 0755))
			if tt.failingTool == "tar" || tt.failingTool == "rm" {
				script := fmt.Sprintf("#!/bin/sh\necho '%s failed' >&2\nexit %d\n", tt.failingTool, tt.exitCode)
				require.NoError(t, os.WriteFile(filepath.Join(bin, tt.failingTool), []byte(script), 0755))
			}

			backupPath := filepath.Join(dir, "backup")
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{Options: option.Options{
					Version: "2.x", Source: "influx", Host: "localhost", SkipVerify: boolPtr(false),
				}},
				DumpName: backupPath, DumpDirRemote: dir, DumpNameTemplate: "backup", RemoveBackup: true,
			}
			generated, err := (&influxdb.Generator{}).Generate(cfg)
			require.NoError(t, err)
			cmd := exec.Command("sh", "-c", generated.Command)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			output, err := cmd.CombinedOutput()
			if tt.exitCode == 0 {
				require.NoError(t, err, "%s", output)
				require.FileExists(t, generated.DumpPath)
				require.NoDirExists(t, backupPath)
				return
			}
			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, tt.exitCode, exitErr.ExitCode(), "%s", output)
			assert.Contains(t, string(output), tt.failingTool+" failed")
			if tt.archive {
				assert.FileExists(t, generated.DumpPath)
			} else {
				assert.NoFileExists(t, generated.DumpPath)
			}
			if tt.backup {
				assert.DirExists(t, backupPath)
			}
		})
	}
}

func TestInfluxDB3Generator_CleanupFailure(t *testing.T) {
	tests := []struct {
		name        string
		failingTool string
		exitCode    int
		cleanupRan  bool
	}{
		{name: "copy failure", failingTool: "cp", exitCode: 31},
		{name: "archive failure", failingTool: "tar", exitCode: 32},
		{name: "cleanup failure", failingTool: "rm", exitCode: 33, cleanupRan: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, tool := range []string{"cp", "tar", "rm"} {
				script := "#!/bin/sh\n"
				if tool == "rm" {
					script += "echo cleanup-ran\n"
				}
				if tool == tt.failingTool {
					code := 33
					if tool == "cp" {
						code = 31
					} else if tool == "tar" {
						code = 32
					}
					script += fmt.Sprintf("exit %d\n", code)
				}
				require.NoError(t, os.WriteFile(filepath.Join(dir, tool), []byte(script), 0755))
			}
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{Options: option.Options{
					Version: "3.x", DataDir: "/data", ClusterId: "cluster", CompactorNode: "node",
				}},
				DumpName: filepath.Join(dir, "backup"), DumpDirRemote: dir, DumpNameTemplate: "backup", RemoveBackup: true,
			}
			generated, err := (&influxdb.Generator{}).Generate(cfg)
			require.NoError(t, err)
			cmd := exec.Command("sh", "-c", generated.Command)
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			output, err := cmd.CombinedOutput()
			if tt.exitCode == 0 {
				require.NoError(t, err, "%s", output)
			} else {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				assert.Equal(t, tt.exitCode, exitErr.ExitCode())
			}
			assert.Equal(t, tt.cleanupRan, strings.Contains(string(output), "cleanup-ran"))
		})
	}
}

func TestInfluxDB3Generator_EnterpriseBackup(t *testing.T) {
	for _, withOptional := range []bool{false, true} {
		t.Run(fmt.Sprintf("optional_files=%t", withOptional), func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source with 'quotes'")
			backup := filepath.Join(dir, "backup with spaces")
			files := []string{
				"compactor/cs/data", "compactor/cd/data", "compactor/c/data",
				"compactor/snapshots/data", "compactor/dbs/data", "compactor/wal/data",
				"node 1/snapshots/data", "node 1/dbs/data", "node 1/wal/data",
				"cluster/catalog/data", "cluster/enterprise",
			}
			optional := []string{
				"cluster/_catalog_checkpoint", "cluster/commercial_license", "cluster/trial_or_home_license",
			}
			if withOptional {
				files = append(files, optional...)
			}
			for _, name := range files {
				file := filepath.Join(source, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
				require.NoError(t, os.WriteFile(file, []byte(name), 0600))
			}
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{Options: option.Options{
					Version: "3.x", DataDir: source, ClusterId: "cluster",
					CompactorNode: "compactor", DataNodes: []string{"node 1", "compactor"},
				}},
				DumpName: backup, DumpDirRemote: dir, DumpNameTemplate: filepath.Base(backup),
				RemoveBackup: true,
			}
			generated, err := (&influxdb.Generator{}).Generate(cfg)
			require.NoError(t, err)
			output, err := exec.Command("sh", "-c", generated.Command).CombinedOutput()
			require.NoError(t, err, "%s", output)
			require.NoDirExists(t, backup)
			extracted := filepath.Join(dir, "extracted")
			require.NoError(t, os.Mkdir(extracted, 0700))
			output, err = exec.Command("tar", "-xzf", generated.DumpPath, "-C", extracted).CombinedOutput()
			require.NoError(t, err, "%s", output)
			for _, name := range files {
				content, err := os.ReadFile(filepath.Join(extracted, filepath.Base(backup), name))
				require.NoError(t, err)
				assert.Equal(t, name, string(content))
			}
			if !withOptional {
				for _, name := range optional {
					assert.NoFileExists(t, filepath.Join(extracted, filepath.Base(backup), name))
				}
			}
		})
	}
}

func TestInfluxDB3Generator_CoreBackup(t *testing.T) {
	for _, withCheckpoint := range []bool{false, true} {
		t.Run(fmt.Sprintf("checkpoint=%t", withCheckpoint), func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source with 'quotes'")
			backup := filepath.Join(dir, "backup with spaces")
			files := []string{"snapshots/data", "dbs/data", "wal/data", "catalog/data"}
			if withCheckpoint {
				files = append(files, "_catalog_checkpoint")
			}
			for _, name := range files {
				file := filepath.Join(source, "node 1", name)
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
				require.NoError(t, os.WriteFile(file, []byte(name), 0600))
			}
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{Options: option.Options{
					Version: "v3.x.core", DataDir: source, NodeId: "node 1",
				}},
				DumpName: backup, DumpDirRemote: dir, DumpNameTemplate: filepath.Base(backup),
				RemoveBackup: true,
			}
			generated, err := (&influxdb.Generator{}).Generate(cfg)
			require.NoError(t, err)
			output, err := exec.Command("sh", "-c", generated.Command).CombinedOutput()
			require.NoError(t, err, "%s", output)
			require.NoDirExists(t, backup)
			extracted := filepath.Join(dir, "extracted")
			require.NoError(t, os.Mkdir(extracted, 0700))
			output, err = exec.Command("tar", "-xzf", generated.DumpPath, "-C", extracted).CombinedOutput()
			require.NoError(t, err, "%s", output)
			for _, name := range files {
				content, err := os.ReadFile(filepath.Join(extracted, filepath.Base(backup), name))
				require.NoError(t, err)
				assert.Equal(t, name, string(content))
			}
			if !withCheckpoint {
				assert.NoFileExists(t, filepath.Join(extracted, filepath.Base(backup), "_catalog_checkpoint"))
			}
		})
	}
}


func boolPtr(v bool) *bool {
	return &v
}
