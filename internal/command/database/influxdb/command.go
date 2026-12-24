package influxdb

import (
	"fmt"
	"path"
	"strings"

	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	cmdCfg "dumper/internal/domain/command-config"
)

type Generator struct{}

type GenCommand struct {
	BaseCommand string
	ArchivePath string
}

// v2 influx backup --host http://127.0.0.1:8086 --token example-local-token --bucket test_bucket /tmp/dumps/dev_test_bucket && tar -czf /tmp/dumps/dev_test_bucket.tar.gz -C /tmp/dumps/ dev_test_bucket && rm -rf /tmp/dumps/dev_test_bucket
// v3.x.core mkdir -m 700 -- '/tmp/dumps/dev_dumper-test-v3' && cp -r -- '/var/lib/influxdb3/data/primary-node/snapshots' '/tmp/dumps/dev_dumper-test-v3/' && cp -r -- '/var/lib/influxdb3/data/primary-node/dbs' '/tmp/dumps/dev_dumper-test-v3/' && cp -r -- '/var/lib/influxdb3/data/primary-node/wal' '/tmp/dumps/dev_dumper-test-v3/' && cp -r -- '/var/lib/influxdb3/data/primary-node/catalog' '/tmp/dumps/dev_dumper-test-v3/' && if [ -f '/var/lib/influxdb3/data/primary-node/_catalog_checkpoint' ]; then cp -- '/var/lib/influxdb3/data/primary-node/_catalog_checkpoint' '/tmp/dumps/dev_dumper-test-v3/'; fi && (umask 077 && tar -czf '/tmp/dumps/dev_dumper-test-v3.tar.gz' -C '/tmp/dumps' -- 'dev_dumper-test-v3')
// v3.x mkdir -m 700 -- '/tmp/dumps/dev_dumper-test-v3' && mkdir -p -- '/tmp/dumps/dev_dumper-test-v3/node0' && cp -r -- '/var/lib/influxdb3/data/node0/cs' '/tmp/dumps/dev_dumper-test-v3/node0/' && cp -r -- '/var/lib/influxdb3/data/node0/cd' '/tmp/dumps/dev_dumper-test-v3/node0/' && cp -r -- '/var/lib/influxdb3/data/node0/c' '/tmp/dumps/dev_dumper-test-v3/node0/' && mkdir -p -- '/tmp/dumps/dev_dumper-test-v3/cluster0' && cp -r -- '/var/lib/influxdb3/data/node0/snapshots' '/tmp/dumps/dev_dumper-test-v3/node0/' && cp -r -- '/var/lib/influxdb3/data/node0/dbs' '/tmp/dumps/dev_dumper-test-v3/node0/' && cp -r -- '/var/lib/influxdb3/data/node0/wal' '/tmp/dumps/dev_dumper-test-v3/node0/' && cp -r -- '/var/lib/influxdb3/data/cluster0/catalog' '/tmp/dumps/dev_dumper-test-v3/cluster0/' && if [ -f '/var/lib/influxdb3/data/cluster0/_catalog_checkpoint' ]; then cp -- '/var/lib/influxdb3/data/cluster0/_catalog_checkpoint' '/tmp/dumps/dev_dumper-test-v3/cluster0/'; fi && cp -r -- '/var/lib/influxdb3/data/cluster0/enterprise' '/tmp/dumps/dev_dumper-test-v3/cluster0/' && if [ -f '/var/lib/influxdb3/data/cluster0/commercial_license' ]; then cp -- '/var/lib/influxdb3/data/cluster0/commercial_license' '/tmp/dumps/dev_dumper-test-v3/cluster0/'; fi && if [ -f '/var/lib/influxdb3/data/cluster0/trial_or_home_license' ]; then cp -- '/var/lib/influxdb3/data/cluster0/trial_or_home_license' '/tmp/dumps/dev_dumper-test-v3/cluster0/'; fi && (umask 077 && tar -czf '/tmp/dumps/dev_dumper-test-v3.tar.gz' -C '/tmp/dumps' -- 'dev_dumper-test-v3')
func (g *Generator) Generate(
	data *cmdCfg.Config,
) (*commandDomain.DBCommand, error) {
	options := data.Database.Options
	if options.Version == "v3.x.core" {
		if options.NodeId == "" || options.NodeId == "." || options.NodeId == ".." ||
			strings.Contains(options.NodeId, "/") {
			return nil, fmt.Errorf("influxdb 3 core requires a valid node_id")
		}
	}
	genCommand := getCommandByVersion(data)

	return &commandDomain.DBCommand{
		Command:  genCommand.BaseCommand,
		DumpPath: genCommand.ArchivePath,
	}, nil
}

func getCommandByVersion(data *cmdCfg.Config) *GenCommand {
	switch data.Database.Options.Version {
	case "2.x":
		return generateComandVersion2x(data)
	case "v3.x.core":
		return generateCommandVersion3Core(data)
	default:
		return generateComandVersion3x(data)
	}
}

func generateComandVersion2x(data *cmdCfg.Config) *GenCommand {
	wrapDocker := docker.NewApp(data)

	backupPath := fmt.Sprintf("%s", data.DumpName)

	options := make([]string, 0, 20)
	addOption := func(key, value string) {
		if value != "" {
			options = append(options, fmt.Sprintf("%s %s", key, value))
		}
	}

	addOption("--token", data.Database.Token)
	addOption("--bucket", data.Database.Options.Bucket)
	addOption("--bucket-id", data.Database.Options.BucketId)
	addOption("--org", data.Database.Options.Organization)
	addOption("--org-id", data.Database.Options.OrganizationId)
	if *data.Database.Options.SkipVerify {
		options = append(options, "--skip-verify")
	}
	addOption("--start", data.Database.Options.Start)
	addOption("--end", data.Database.Options.End)
	addOption("--filter", data.Database.Options.Filter)

	command := fmt.Sprintf(
		"%s backup --host %s:%s %s",
		data.Database.Options.Source,
		data.Database.Options.Host,
		data.Database.Port,
		strings.Join(options, " "),
	)

	command += fmt.Sprintf(" %s", backupPath)

	command = wrapDocker.Wrapper(command)

	archivePath := backupPath + ".tar.gz"
	command = fmt.Sprintf(
		"%s && tar -czf %s -C %s %s",
		command,
		archivePath,
		data.DumpDirRemote,
		data.DumpNameTemplate,
	)

	if data.RemoveBackup {
		command = fmt.Sprintf("%s && rm -rf %s ", command, backupPath)
	}

	return &GenCommand{
		BaseCommand: command,
		ArchivePath: archivePath,
	}
}

func quoteShell(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func finishVersion3Backup(data *cmdCfg.Config, commands []string) *GenCommand {
	archivePath := data.DumpName + ".tar.gz"
	command := docker.NewApp(data).Wrapper(strings.Join(commands, " && "))
	command = fmt.Sprintf(
		"%s && (umask 077 && tar -czf %s -C %s -- %s)",
		command,
		quoteShell(archivePath),
		quoteShell(data.DumpDirRemote),
		quoteShell(data.DumpNameTemplate),
	)
	if data.RemoveBackup {
		command = fmt.Sprintf("%s && rm -rf -- %s", command, quoteShell(data.DumpName))
	}

	return &GenCommand{BaseCommand: command, ArchivePath: archivePath}
}

func generateCommandVersion3Core(data *cmdCfg.Config) *GenCommand {
	options := data.Database.Options
	source := path.Join(options.DataDir, options.NodeId)
	backupPath := data.DumpName
	commands := []string{fmt.Sprintf("mkdir -m 700 -- %s", quoteShell(backupPath))}
	for _, name := range []string{"snapshots", "dbs", "wal", "catalog"} {
		commands = append(commands, fmt.Sprintf("cp -r -- %s %s",
			quoteShell(path.Join(source, name)), quoteShell(backupPath+"/")))
	}
	checkpoint := quoteShell(path.Join(source, "_catalog_checkpoint"))
	commands = append(commands, fmt.Sprintf("if [ -f %s ]; then cp -- %s %s; fi",
		checkpoint, checkpoint, quoteShell(backupPath+"/")))
	return finishVersion3Backup(data, commands)
}

func generateComandVersion3x(data *cmdCfg.Config) *GenCommand {
	options := data.Database.Options
	quote := quoteShell
	backupPath := data.DumpName
	commands := []string{fmt.Sprintf("mkdir -m 700 -- %s", quote(backupPath))}
	addNodeDir := func(node string) {
		commands = append(commands, fmt.Sprintf("mkdir -p -- %s", quote(path.Join(backupPath, node))))
	}
	copyPath := func(id, name string) {
		source := path.Join(options.DataDir, id, name)
		destination := path.Join(backupPath, id) + "/"
		commands = append(commands, fmt.Sprintf("cp -r -- %s %s", quote(source), quote(destination)))
	}
	copyOptionalFile := func(id, name string) {
		source := quote(path.Join(options.DataDir, id, name))
		destination := quote(path.Join(backupPath, id) + "/")
		commands = append(commands, fmt.Sprintf("if [ -f %s ]; then cp -- %s %s; fi", source, source, destination))
	}

	addNodeDir(options.CompactorNode)
	for _, name := range []string{"cs", "cd", "c"} {
		copyPath(options.CompactorNode, name)
	}
	nodes := append([]string{options.CompactorNode}, options.DataNodes...)
	seen := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		if seen[node] {
			continue
		}
		seen[node] = true
		addNodeDir(node)
		for _, name := range []string{"snapshots", "dbs", "wal"} {
			copyPath(node, name)
		}
	}
	addNodeDir(options.ClusterId)
	copyPath(options.ClusterId, "catalog")
	copyOptionalFile(options.ClusterId, "_catalog_checkpoint")
	copyPath(options.ClusterId, "enterprise")
	copyOptionalFile(options.ClusterId, "commercial_license")
	copyOptionalFile(options.ClusterId, "trial_or_home_license")

	return finishVersion3Backup(data, commands)
}
