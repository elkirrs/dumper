package cockroachdb

import (
	"path/filepath"
	"testing"

	cmdCfg "dumper/internal/domain/command-config"
	"dumper/internal/domain/config/option"

	"github.com/stretchr/testify/require"
)

func newConfig() *cmdCfg.Config {
	return &cmdCfg.Config{
		Database: cmdCfg.Database{
			Name: "app",
			Port: "26257",
			Options: option.Options{
				Source:            "cockroach",
				DataDir:           "/var/lib/cockroach/extern",
				Host:              "127.0.0.1",
				Insecure:          boolPtr(true),
				BackupFullCluster: boolPtr(false),
				Shard:             "1",
				SystemTime:        "10s",
			},
		},
		DumpName:         "/tmp/dumps/server_app_2026.12.18",
		DumpNameTemplate: "server_app_2026.12.18",
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func TestGenerateDatabaseBackup(t *testing.T) {
	cfg := newConfig()

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.Equal(t, cfg.DumpName+".tar.gz", result.DumpPath)
	require.Contains(t, result.Command,
		`BACKUP DATABASE "app" INTO 'nodelocal://1/server_app_2026.12.18' AS OF SYSTEM TIME '-10s'`)
	require.Contains(t, result.Command, `--port="26257"`)
	require.Contains(t, result.Command, " --insecure")
	require.Contains(t, result.Command, `tar -czf /tmp/dumps/server_app_2026.12.18.tar.gz`)
}

func TestGenerateTableBackup(t *testing.T) {
	cfg := newConfig()
	cfg.Database.Name = `app"database`
	cfg.Database.Options.IncTables = []string{`first`, `second"table`}

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.Contains(t, result.Command,
		`BACKUP "app""database"."first", "app""database"."second""table" INTO`)
	require.NotContains(t, result.Command, "BACKUP DATABASE")
}

func TestGenerateFullClusterBackup(t *testing.T) {
	for _, tt := range []struct {
		name        string
		fullCluster *bool
	}{
		{name: "explicit", fullCluster: boolPtr(true)},
		{name: "default", fullCluster: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newConfig()
			cfg.Database.Options.BackupFullCluster = tt.fullCluster

			result, err := (&Generator{}).Generate(cfg)

			require.NoError(t, err)
			require.Contains(t, result.Command, `BACKUP INTO 'nodelocal://1/server_app_2026.12.18'`)
			require.NotContains(t, result.Command, `DATABASE "app"`)
		})
	}
}

func TestGenerateUsesDefaultSystemTime(t *testing.T) {
	cfg := newConfig()
	cfg.Database.Options.SystemTime = ""

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.Contains(t, result.Command, "AS OF SYSTEM TIME '-10s'")
}

func TestGenerateIgnoresEmptyTables(t *testing.T) {
	cfg := newConfig()
	cfg.Database.Options.IncTables = []string{"", "  ", "records"}

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.Contains(t, result.Command, `BACKUP "app"."records" INTO`)
	require.NotContains(t, result.Command, `"app".""`)
}

func TestGenerateConnectionOptions(t *testing.T) {
	cfg := newConfig()
	cfg.Database.User = "backup"
	cfg.Database.Options.Insecure = boolPtr(false)
	cfg.Database.Options.CertsDir = "/etc/cockroach/certs"
	cfg.Database.Options.CertPrincipalMap = "node.example:backup"
	cfg.Database.Options.OauthIssuer = "https://issuer.example"
	cfg.Database.Options.OauthClientId = "client-id"
	cfg.Database.Options.OauthScope = "openid"

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.NotContains(t, result.Command, " --insecure")
	for _, value := range []string{
		`--user="backup"`,
		`--host="127.0.0.1"`,
		`--port="26257"`,
		`--certs-dir="/etc/cockroach/certs"`,
		`--cert-principal-map="node.example:backup"`,
		`--oauth-issuer="https://issuer.example"`,
		`--oauth-client-id="client-id"`,
		`--oauth-scope="openid"`,
	} {
		require.Contains(t, result.Command, value)
	}
}

func TestGenerateConnectionURLOverridesHostAndPort(t *testing.T) {
	cfg := newConfig()
	cfg.Database.Options.Url = "postgresql://backup@db.example:26257/defaultdb?sslmode=verify-full"

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	require.Contains(t, result.Command, `--url="postgresql://backup@db.example:26257/defaultdb?sslmode=verify-full"`)
	require.NotContains(t, result.Command, `--host=`)
	require.NotContains(t, result.Command, `--port=`)
}

func TestGenerateRemovesBackupCollection(t *testing.T) {
	cfg := newConfig()
	cfg.RemoveBackup = true

	result, err := (&Generator{}).Generate(cfg)

	require.NoError(t, err)
	expected := filepath.Join(cfg.Database.Options.DataDir, cfg.DumpNameTemplate)
	require.Contains(t, result.Command, "rm -rf "+expected)
}

func TestPrepareDatabaseNameEscapesIdentifiers(t *testing.T) {
	cfg := newConfig()
	cfg.Database.Name = `sales"2026`
	cfg.Database.Options.IncTables = []string{`order"items`, "customers"}

	require.Equal(t,
		`"sales""2026"."order""items", "sales""2026"."customers"`,
		prepareDatabaseName(cfg),
	)
}
