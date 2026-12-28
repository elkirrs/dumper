package docker

type Docker struct {
	Command string `yaml:"command"`
	Execute string `yaml:"exec" default:"bash -c"`
	Enabled *bool  `yaml:"enabled" default:"false"`
}
