package mapping

import "dumper/internal/domain/config/database"

type DriverInfo struct {
	DefaultCommand string
	DefaultPort    string
	Formats        map[string]struct{}
	Overrides      map[string]string
}

var dbDrivers = map[database.DriverName]DriverInfo{
	database.DriverMariaDB: {
		DefaultCommand: "mariadb-dump",
		DefaultPort:    "3306",
		Formats:        map[string]struct{}{"sql": {}},
	},
	database.DriverMongo: {
		DefaultCommand: "mongodump",
		DefaultPort:    "27015",
		Formats:        map[string]struct{}{"bson": {}, "archive": {}},
	},
	database.DriverMSSQL: {
		DefaultCommand: "sqlcmd",
		DefaultPort:    "27015",
		Formats:        map[string]struct{}{"bac": {}, "bacpac": {}},
		Overrides:      map[string]string{"bacpac": "sqlpackage"},
	},
	database.DriverMySQL: {
		DefaultCommand: "mysqldump",
		DefaultPort:    "3306",
		Formats:        map[string]struct{}{"sql": {}},
	},
	database.DriverPSQL: {
		DefaultCommand: "pg_dump",
		DefaultPort:    "5432",
		Formats:        map[string]struct{}{"plain": {}, "dump": {}, "tar": {}},
	},
	database.DriverRedis: {
		DefaultCommand: "redis-cli",
		DefaultPort:    "6379",
		Formats:        map[string]struct{}{"rdb": {}},
	},
	database.DriverSQLite: {
		DefaultCommand: "sqlite3",
		DefaultPort:    "",
		Formats:        map[string]struct{}{"sql": {}},
	},
	database.DriverNeo4j: {
		DefaultCommand: "neo4j-admin",
		DefaultPort:    "",
		Formats:        map[string]struct{}{"dump": {}},
	},
	database.DriverDynamoDB: {
		DefaultCommand: "aws",
		DefaultPort:    "",
		Formats:        map[string]struct{}{"json": {}},
	},
	database.DriverInfluxDB: {
		DefaultCommand: "influx",
		DefaultPort:    "8086",
		Formats:        map[string]struct{}{"tar": {}},
	},
	database.DriverDB2: {
		DefaultCommand: "db2",
		DefaultPort:    "50000",
		Formats:        map[string]struct{}{"0.db2": {}},
	},
	database.DriverFirebird: {
		DefaultCommand: "gbak",
		DefaultPort:    "3050",
		Formats:        map[string]struct{}{"fbk": {}},
	},
	database.DriverCassandra: {
		DefaultCommand: "nodetool",
		DefaultPort:    "9042",
		Formats:        map[string]struct{}{"tar": {}},
	},
	database.DriverOpenSearch: {
		DefaultCommand: "curl",
		DefaultPort:    "9200",
		Formats:        map[string]struct{}{"tar": {}},
	},
	database.DriverElastic: {
		DefaultCommand: "curl",
		DefaultPort:    "9200",
		Formats:        map[string]struct{}{"tar": {}},
	},
	database.DriverCockroachDB: {
		DefaultCommand: "cockroach",
		DefaultPort:    "26257",
		Formats:        map[string]struct{}{"tar": {}},
	},
	database.DriverScyllaDB: {
		DefaultCommand: "nodetool",
		DefaultPort:    "9042",
		Formats:        map[string]struct{}{"tar": {}},
	},
}

func IsValidFormatDump(driverName database.DriverName, format string) bool {
	if driver, ok := dbDrivers[driverName]; ok {
		_, exists := driver.Formats[format]
		return exists
	}
	return false
}

func GetDBSource(driverName database.DriverName, format string) string {
	driver, ok := dbDrivers[driverName]
	if !ok {
		return ""
	}

	if driver.Overrides != nil {
		if cmd, exists := driver.Overrides[format]; exists {
			return cmd
		}
	}

	return driver.DefaultCommand
}

func GetDefaultDBPort(driverName database.DriverName) string {
	driver, ok := dbDrivers[driverName]
	if !ok {
		return ""
	}
	return driver.DefaultPort
}
