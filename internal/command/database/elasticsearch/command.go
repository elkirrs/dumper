package elasticsearch

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
	"dumper/pkg/utils/template"
)

type Generator struct{}

// curl -f -X GET http://127.0.0.1:9201/_snapshot/dev_elastic_container -k  || curl -X PUT http://127.0.0.1:9201/_snapshot/dev_elastic_container -H "Content-Type: application/json" -d '{"settings":{"location":"/tmp/dumper-elastic-container/dev_elastic_container"},"type":"fs"}' -k  && curl -X PUT http://127.0.0.1:9201/_snapshot/dev_elastic_container/1798097941?wait_for_completion=true -H "Content-Type: application/json" -d '{"ignore_unavailable":false,"include_global_state":false,"indices":"filler_data_*"}' -k  && curl -X PUT http://127.0.0.1:9201/_snapshot/dev_elastic_container -H "Content-Type: application/json" -d '{"settings":{"location":"/tmp/dumper-elastic-container/dev_elastic_container"},"type":"fs"}' -k  && tar -czf /tmp/dumps/dev_elastic_container.tar.gz -C /tmp/dumper-elastic-container dev_elastic_container && curl -X PUT http://127.0.0.1:9201/_snapshot/dev_elastic_container -H "Content-Type: application/json" -d '{"settings":{"location":"/tmp/dumper-elastic-container/dev_elastic_container"},"type":"fs"}' -k  && curl -X DELETE http://127.0.0.1:9201/_snapshot/dev_elastic_container -H "Content-Type: application/json" -k && rm -Rf /tmp/dumper-elastic-container/dev_elastic_container
func (g *Generator) Generate(data *cmdCfg.Config) (*commandDomain.DBCommand, error) {
	wrapDocker := docker.NewApp(data)

	ext := ".tar.gz"

	authData := curlAuth(data)
	snapshotFullDir := template.GetFullPath(data.Database.Options.SnapPath, data.DumpNameTemplate)

	command := fmt.Sprintf(
		"%s -f -X GET %s:%s/_snapshot/%s %s",
		data.Database.Options.Source,
		data.Database.Options.Host,
		data.Database.Port,
		data.DumpNameTemplate,
		authData,
	)

	command = wrapDocker.Wrapper(command)

	subCommand := fmt.Sprintf(
		"%s -X PUT %s:%s/_snapshot/%s -H \"Content-Type: application/json\" -d '%s' %s",
		data.Database.Options.Source,
		data.Database.Options.Host,
		data.Database.Port,
		data.DumpNameTemplate,
		createRepository(snapshotFullDir),
		authData,
	)
	command += " || " + wrapDocker.Wrapper(subCommand)

	command += fmt.Sprintf(
		" && %s -X PUT %s:%s/_snapshot/%s/%s?wait_for_completion=true -H \"Content-Type: application/json\" -d '%s' %s",
		data.Database.Options.Source,
		data.Database.Options.Host,
		data.Database.Port,
		data.DumpNameTemplate,
		strconv.FormatInt(time.Now().Unix(), 10),
		createBodySnapshot(data),
		authData,
	)

	command += " && " + wrapDocker.Wrapper(subCommand)

	archiveNamePath := fmt.Sprintf("%s%s", data.DumpName, ext)

	command += fmt.Sprintf(
		" && tar -czf %s -C %s %s",
		archiveNamePath,
		data.Database.Options.SnapPath,
		data.DumpNameTemplate,
	)

	subCommand += fmt.Sprintf(
		" && %s -X DELETE %s:%s/_snapshot/%s -H \"Content-Type: application/json\" %s",
		data.Database.Options.Source,
		data.Database.Options.Host,
		data.Database.Port,
		data.DumpNameTemplate,
		authData,
	)

	command += " && " + subCommand

	command += fmt.Sprintf(
		"&& rm -Rf %s",
		snapshotFullDir,
	)

	return &commandDomain.DBCommand{
		Command:  command,
		DumpPath: archiveNamePath,
	}, nil
}

func curlAuth(data *cmdCfg.Config) string {
	auth := ""

	if data.Database.User != "" {
		auth += fmt.Sprintf("-u %s:%s ", data.Database.User, data.Database.Password)
	}

	if data.Database.Token != "" {
		auth += fmt.Sprintf(`-H "Authorization: %s" `, data.Database.Token)
	}

	if data.Database.Options.CACertPath != "" {
		auth += fmt.Sprintf("--cacert %s ", data.Database.Options.CACertPath)
	}

	if data.Database.Options.KeyPath != "" {
		auth += fmt.Sprintf("--key %s ", data.Database.Options.KeyPath)
	}

	if data.Database.Options.CertPath != "" {
		if data.Database.Options.KeyPass != "" {
			auth += fmt.Sprintf(
				"--cert %s:%s ",
				data.Database.Options.CertPath,
				data.Database.Options.KeyPass,
			)
		} else {
			auth += fmt.Sprintf("--cert %s ", data.Database.Options.CertPath)
		}
	}

	if len(auth) == 0 {
		auth += "-k "
	}

	return auth
}

func createRepository(locationSnapshot string) string {
	repository := make(map[string]any)
	repository["type"] = "fs"

	settings := make(map[string]string)

	settings["location"] = locationSnapshot

	repository["settings"] = settings

	jsonData, _ := json.Marshal(repository)
	return string(jsonData)
}

func createBodySnapshot(data *cmdCfg.Config) string {
	body := make(map[string]any)

	body["indices"] = "*"
	if len(data.Database.Options.Indices) != 0 {
		body["indices"] = strings.Join(data.Database.Options.Indices, ",")
	}

	body["ignore_unavailable"] = data.Database.Options.IgnoreUnavailable
	body["include_global_state"] = data.Database.Options.IncludeGlobalState

	jsonData, _ := json.Marshal(body)
	return string(jsonData)
}
