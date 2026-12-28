package opensearch_test

import (
	"archive/tar"
	"compress/gzip"
	"dumper/internal/command/database/opensearch"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	configDocker "dumper/internal/domain/config/docker"
	"dumper/internal/domain/config/option"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenSearchGenerator_Generate_Variations(t *testing.T) {
	trueVal := true
	falseVal := false
	tests := []struct {
		name             string
		config           *cmdCfg.Config
		expectedContains []string
		expectedArchive  string
	}{
		{
			name: "minimal config",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port: "9200",
					Options: option.Options{
						Source:   "curl",
						Host:     "http://localhost",
						SnapPath: "/backup",
					},
				},
				DumpName:         "dump",
				DumpNameTemplate: "repo",
			},
			expectedContains: []string{
				"curl -f -X GET http://localhost:9200/_snapshot/repo",
				"_snapshot/repo/",
				"tar -czf dump.tar.gz",
				"rm -Rf /backup/repo",
			},
			expectedArchive: "dump.tar.gz",
		},
		{
			name: "basic auth enabled",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					User:     "admin",
					Password: "secret",
					Port:     "9200",
					Options: option.Options{
						Source:   "curl",
						Host:     "https://node",
						SnapPath: "/data",
					},
				},
				DumpName:         "secure",
				DumpNameTemplate: "repo_secure",
			},
			expectedContains: []string{
				"-u admin:secret",
			},
			expectedArchive: "secure.tar.gz",
		},
		{
			name: "token auth enabled",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Token: "Bearer abc123",
					Port:  "9200",
					Options: option.Options{
						Source:   "curl",
						Host:     "https://cluster",
						SnapPath: "/snapshots",
					},
				},
				DumpName:         "token_dump",
				DumpNameTemplate: "repo_token",
			},
			expectedContains: []string{
				`Authorization: Bearer abc123`,
			},
			expectedArchive: "token_dump.tar.gz",
		},
		{
			name: "custom certificate with key pass",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port: "9200",
					Options: option.Options{
						Source:     "curl",
						Host:       "https://secure-node",
						CACertPath: "/certs/ca.crt",
						CertPath:   "/certs/crt.crt",
						KeyPath:    "/certs/private.key",
						KeyPass:    "keypass",
						SnapPath:   "/mnt",
					},
				},
				DumpName:         "cert_dump",
				DumpNameTemplate: "repo_cert",
			},
			expectedContains: []string{
				"--cacert /certs/ca.crt",
				"--key /certs/private.key",
				"--cert /certs/crt.crt:keypass",
			},
			expectedArchive: "cert_dump.tar.gz",
		},
		{
			name: "repository creation fallback present",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port: "9200",
					Options: option.Options{
						Source:   "curl",
						Host:     "http://os",
						SnapPath: "/opt",
					},
				},
				DumpName:         "fallback",
				DumpNameTemplate: "repo_fb",
			},
			expectedContains: []string{
				"|| curl -f -X PUT",
			},
			expectedArchive: "fallback.tar.gz",
		},
		{
			name: "with custom indices and global state options",
			config: &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port: "9200",
					Options: option.Options{
						Source:             "curl",
						Host:               "http://localhost",
						SnapPath:           "/snapshots",
						Indices:            []string{"logs", "metrics"},
						IgnoreUnavailable:  &trueVal,
						IncludeGlobalState: &falseVal,
					},
				},
				DumpName:         "indices_backup",
				DumpNameTemplate: "repo_indices",
			},
			expectedContains: []string{
				`"indices":"logs,metrics"`,
				`"ignore_unavailable":true`,
				`"include_global_state":false`,
			},
			expectedArchive: "indices_backup.tar.gz",
		},
	}

	gen := opensearch.Generator{}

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

func TestOpenSearchGenerator_CommandIntegrity(t *testing.T) {

	cfg := &cmdCfg.Config{
		Database: cmdCfg.Database{
			Port: "9200",
			Options: option.Options{
				Source:   "curl",
				Host:     "http://localhost",
				SnapPath: "/data",
			},
		},
		DumpName:         "prod_backup",
		DumpNameTemplate: "repo_prod",
	}

	gen := opensearch.Generator{}

	cmd, err := gen.Generate(cfg)

	require.NoError(t, err)

	assert.Contains(t, cmd.Command,
		"_snapshot/repo_prod",
	)

	assert.Contains(t, cmd.Command,
		"wait_for_completion=true",
	)

	assert.Contains(t, cmd.Command,
		"tar -czf prod_backup.tar.gz",
	)

	assert.Equal(t, "prod_backup.tar.gz", cmd.DumpPath)
}

func TestOpenSearchGeneratorRunsDockerRequestsAndArchivesOnHost(t *testing.T) {
	dir := t.TempDir()
	curl := `#!/bin/sh
method=
url=
while [ "$#" -gt 0 ]; do
	case "$1" in
		-X) method=$2; shift 2 ;;
		http://*) url=$1; shift ;;
		*) shift ;;
	esac
done
printf '%s %s\n' "$method" "$url" >> "$CURL_LOG"
case "$method:$url" in
	GET:*) exit 22 ;;
	PUT:*wait_for_completion*)
		if [ "${FAIL_SNAPSHOT:-}" = 1 ]; then exit 22; fi
		mkdir -p "$SNAPSHOT_DIR"
		printf 'snapshot data' > "$SNAPSHOT_DIR/data"
		;;
esac
`
	wrapper := `#!/bin/sh
if [ "$1" != "bash" ] || [ "$2" != "-c" ]; then exit 1; fi
case "$3" in curl\ *) ;; *) echo "non-HTTP command in Docker" >&2; exit 1;; esac
printf '%s\n' "$3" >> "$DOCKER_LOG"
exec "$@"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docker-mock"), []byte(wrapper), 0755))

	for _, test := range []struct {
		name   string
		docker bool
		fail   bool
	}{
		{name: "native"},
		{name: "docker", docker: true},
		{name: "failed snapshot", docker: true, fail: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			snapshotDir := filepath.Join(root, "snapshots", "repo")
			cfg := &cmdCfg.Config{
				Database: cmdCfg.Database{
					Port:    "9200",
					Options: option.Options{Source: "curl", Host: "http://localhost", SnapPath: filepath.Dir(snapshotDir)},
					Docker:  configDocker.Docker{Enabled: &test.docker, Command: filepath.Join(dir, "docker-mock"), Execute: "bash -c"},
				},
				DumpName:         filepath.Join(root, "dump"),
				DumpNameTemplate: "repo",
			}
			result, err := (&opensearch.Generator{}).Generate(cfg)
			require.NoError(t, err)

			command := exec.Command("bash", "-o", "pipefail", "-c", result.Command)
			command.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"CURL_LOG="+filepath.Join(root, "curl.log"),
				"DOCKER_LOG="+filepath.Join(root, "docker.log"),
				"SNAPSHOT_DIR="+snapshotDir,
			)
			if test.fail {
				command.Env = append(command.Env, "FAIL_SNAPSHOT=1")
			}
			output, err := command.CombinedOutput()
			if test.fail {
				require.Error(t, err, string(output))
				require.NoFileExists(t, result.DumpPath)
				return
			}
			require.NoError(t, err, string(output))
			require.NoDirExists(t, snapshotDir)
			file, err := os.Open(result.DumpPath)
			require.NoError(t, err)
			defer file.Close()
			gz, err := gzip.NewReader(file)
			require.NoError(t, err)
			defer gz.Close()
			archive := tar.NewReader(gz)
			var content []byte
			for {
				header, err := archive.Next()
				if err == io.EOF {
					break
				}
				require.NoError(t, err)
				if header.Name == "repo/data" {
					content, err = io.ReadAll(archive)
					require.NoError(t, err)
				}
			}
			require.Equal(t, "snapshot data", string(content))
			if test.docker {
				calls, err := os.ReadFile(filepath.Join(root, "docker.log"))
				require.NoError(t, err)
				require.Equal(t, 4, strings.Count(string(calls), "\n"))
			}
		})
	}
}
