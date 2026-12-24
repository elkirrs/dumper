package dynamodb

import (
	"fmt"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
)

type Generator struct{}

// env AWS_ACCESS_KEY_ID=local AWS_SECRET_ACCESS_KEY=local AWS_EC2_METADATA_DISABLED=true AWS_CONFIG_FILE=/dev/null AWS_SHARED_CREDENTIALS_FILE=/dev/null aws dynamodb scan --table-name filler_data_1 --region us-east-1 --endpoint-url http://127.0.0.1:8000 > /tmp/dumps/dev_filler_data_1_2026.12.20_22-11-34.json
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := "json"

	fileName := fmt.Sprintf("%s.%s", data.DumpName, ext)
	remotePath := fmt.Sprintf("%s", fileName)

	// DynamoDB backup using AWS CLI
	// We'll use scan to export data to JSON format
	command := fmt.Sprintf(
		"%s dynamodb scan",
		data.Database.Options.Source,
	)

	options := make([]string, 0, 10)
	addOption := func(option, value string) {
		if value != "" {
			options = append(options, fmt.Sprintf("%s %s", option, value))
		}
	}

	addOption("--table-name", data.Database.Name)
	// Add region if specified
	addOption("--region", data.Database.Options.Region)
	// Add AWS profile if specified
	addOption("--profile", data.Database.Options.Profile)
	// Add endpoint URL if specified (for local DynamoDB)
	addOption("--endpoint-url", data.Database.Options.Endpoint)

	command = fmt.Sprintf("%s %s", command, strings.Join(options, " "))
	command = wrapDocker.Wrapper(command)

	if data.Archive {
		remotePath += ".gz"
		command += fmt.Sprintf(" | gzip > %s", remotePath)
	} else {
		command += fmt.Sprintf(" > %s", remotePath)
	}

	if data.DumpLocation == "server" {
		return &commandDomain.DBCommand{
			Command:  command,
			DumpPath: remotePath,
		}, nil
	}

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: remotePath,
	}, nil
}
