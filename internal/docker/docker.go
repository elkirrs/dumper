package docker

import (
	"fmt"
	"strings"

	commandConfig "dumper/internal/domain/command-config"
)

const placeholder = "{%cmd%}"

type Docker struct {
	config *commandConfig.Config
}

func NewApp(
	config *commandConfig.Config,
) *Docker {
	return &Docker{
		config: config,
	}
}

func (d *Docker) Wrapper(command string) string {
	docker := d.config.Database.Docker

	if docker.Enabled == nil || !*docker.Enabled {
		return command
	}

	if strings.Contains(docker.Command, placeholder) {
		return strings.ReplaceAll(docker.Command, placeholder, command)
	}

	escaped := strings.ReplaceAll(command, `'`, `'\''`)
	return fmt.Sprintf("%s %s '%s'", docker.Command, docker.Execute, escaped)
}
