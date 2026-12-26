package flags

import (
	"flag"
)

type Flags struct {
	Config   string
	LogLevel string
}

func Get() Flags {
	// flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	config := flag.String("config", "", "config file")
	logLevel := flag.String("log-level", "", "log level")
	flag.Parse()

	return Flags{
		Config:   *config,
		LogLevel: *logLevel,
	}
}
