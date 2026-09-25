package validation

import (
	"dumper/internal/domain/config"
	"dumper/internal/domain/config/server"
	"dumper/internal/domain/config/setting"
	sshConfig "dumper/internal/domain/config/ssh-config"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateServerUsesGlobalPassword(t *testing.T) {
	cfg := &config.Config{
		Settings: &setting.Settings{
			SSH: &sshConfig.SSHConfig{Password: "global-password"},
		},
		Servers: map[string]server.Server{
			"production": {
				Host: "db.example.com",
				User: "backup",
			},
		},
	}

	err := validateServer(New(), cfg)

	require.NoError(t, err)
}
