package docker

import (
	commandConfig "dumper/internal/domain/command-config"
	configDocker "dumper/internal/domain/config/docker"
	"os/exec"
	"testing"
)

func TestWrapperPreservesCommandArgument(t *testing.T) {
	enabled := true
	config := &commandConfig.Config{}
	config.Database.Docker = configDocker.Docker{
		Enabled: &enabled,
		Command: `printf '%s'`,
	}

	for _, command := range []string{
		"",
		`echo 'hello'`,
		`'one' "two" $HOME $(echo unsafe) \`,
		"first line\n'second line'",
	} {
		t.Run(command, func(t *testing.T) {
			wrapped := NewApp(config).Wrapper(command)
			output, err := exec.Command("sh", "-c", wrapped).Output()
			if err != nil {
				t.Fatalf("execute %q: %v", wrapped, err)
			}
			if string(output) != command {
				t.Fatalf("got %q, want %q", output, command)
			}
		})
	}
}

func TestWrapperPreservesExistingModes(t *testing.T) {
	enabled, disabled := true, false
	for _, test := range []struct {
		name    string
		docker  configDocker.Docker
		command string
		want    string
	}{
		{"disabled", configDocker.Docker{Enabled: &disabled}, "echo 'value'", "echo 'value'"},
		{"nil enabled", configDocker.Docker{}, "echo 'value'", "echo 'value'"},
		{"placeholder", configDocker.Docker{Enabled: &enabled, Command: `bash -c "source profile && {%cmd%}"`}, "echo 'value'", `bash -c "source profile && echo 'value'"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := &commandConfig.Config{}
			config.Database.Docker = test.docker
			if got := NewApp(config).Wrapper(test.command); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
