package redis

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
)

type Generator struct{}

// redis-cli -h 127.0.0.1 -p 6379 -a change_me --rdb - > /tmp/dumps/dumper_redis.rdb
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "rdb"

	remotePath := fmt.Sprintf("%s.%s", data.DumpName, ext)
	options := make([]string, 0, 10)

	addOption := func(name, val string) {
		if val != "" {
			options = append(options, fmt.Sprintf("%s %s", name, val))
		}
	}

	host := data.Database.Options.Host
	if host == "" || host == "http://127.0.0.1" {
		host = "127.0.0.1"
	}
	addOption("-h", host)
	addOption("-p", data.Database.Port)
	addOption("-a", data.Database.Password)

	client := fmt.Sprintf(
		"%s %s",
		data.Database.Options.Source,
		strings.Join(options, " "),
	)

	command := wrapDocker.Wrapper(client + " --rdb -")

	if data.Archive {
		remotePath += ".gz"
		command += " | gzip"
	}

	command += " > " + remotePath

	if data.Database.Options.Mode == "save" {
		save := fmt.Sprintf(
			"%s SAVE ",
			client,
		)
		command = wrapDocker.Wrapper(save) + " && " + command
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}
