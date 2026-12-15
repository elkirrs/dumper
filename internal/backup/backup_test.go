package backup

import (
	"strings"
	"testing"

	"dumper/internal/domain/config"
	"dumper/internal/domain/config/setting"
)

func TestRunRejectsUnimplementedDumpLocationsBeforeConnecting(t *testing.T) {
	for _, location := range []string{"local-ssh", "local-direct"} {
		t.Run(location, func(t *testing.T) {
			app := &Backup{
				cfg: &config.Config{
					Settings: &setting.Settings{DumpLocation: location},
				},
			}

			err := app.Run()
			if err == nil {
				t.Fatal("expected unsupported dump location error")
			}
			if !strings.Contains(err.Error(), location) {
				t.Fatalf("expected error to include %q, got %v", location, err)
			}
		})
	}
}
