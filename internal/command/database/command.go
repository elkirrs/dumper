package database

import (
	"context"
	"fmt"

	"dumper/internal/command/database/cassandra"
	"dumper/internal/command/database/cockroachdb"
	"dumper/internal/command/database/db2"
	"dumper/internal/command/database/dynamodb"
	"dumper/internal/command/database/elasticsearch"
	"dumper/internal/command/database/firebird"
	"dumper/internal/command/database/influxdb"
	"dumper/internal/command/database/mariadb"
	"dumper/internal/command/database/mongodb"
	"dumper/internal/command/database/mssql"
	"dumper/internal/command/database/mysql"
	"dumper/internal/command/database/neo4j"
	"dumper/internal/command/database/opensearch"
	"dumper/internal/command/database/postgres"
	"dumper/internal/command/database/redis"
	"dumper/internal/command/database/sqlite"
	"dumper/internal/docker"
	commandDomain "dumper/internal/domain/command"
	commandConfig "dumper/internal/domain/command-config"
	dbdriver "dumper/internal/domain/config/database"
)

type Settings struct {
	ctx    context.Context
	Config *commandConfig.Config
}

func NewApp(
	ctx context.Context,
	config *commandConfig.Config,
) *Settings {
	return &Settings{
		ctx:    ctx,
		Config: config,
	}
}

type Generator interface {
	Generate(*commandConfig.Config) (*commandDomain.DBCommand, error)
}

var dataBaseGeneratorList = map[dbdriver.DriverName]Generator{
	dbdriver.DriverPSQL:        &postgres.Generator{},
	dbdriver.DriverMySQL:       &mysql.Generator{},
	dbdriver.DriverMongo:       &mongodb.Generator{},
	dbdriver.DriverSQLite:      &sqlite.Generator{},
	dbdriver.DriverMariaDB:     &mariadb.Generator{},
	dbdriver.DriverRedis:       &redis.Generator{},
	dbdriver.DriverMSSQL:       &mssql.Generator{},
	dbdriver.DriverNeo4j:       &neo4j.Generator{},
	dbdriver.DriverDynamoDB:    &dynamodb.Generator{},
	dbdriver.DriverInfluxDB:    &influxdb.Generator{},
	dbdriver.DriverDB2:         &db2.Generator{},
	dbdriver.DriverFirebird:    &firebird.Generator{},
	dbdriver.DriverCassandra:   &cassandra.Generator{},
	dbdriver.DriverOpenSearch:  &opensearch.Generator{},
	dbdriver.DriverElastic:     &elasticsearch.Generator{},
	dbdriver.DriverCockroachDB: &cockroachdb.Generator{},
}

func (s *Settings) GetCommand() (*commandDomain.DBCommand, error) {
	generator, ok := dataBaseGeneratorList[s.Config.Database.Driver]

	if !ok {
		return nil, fmt.Errorf("unsupported database driver: %s", s.Config.Database.Driver)
	}

	cmdData, err := generator.Generate(s.Config)
	if err != nil {
		return nil, err
	}

	if *s.Config.Database.Docker.Enabled {
		dockerApp := docker.NewApp(s.ctx, cmdData, s.Config)
		dockerApp.Prepare()
	}

	return cmdData, nil
}
