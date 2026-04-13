package config

// ZerologLevel is a log level string accepted by zerolog (trace|debug|info|warn|error|fatal|panic).
type ZerologLevel string

// ZerologOutputType identifies the kind of output destination.
type ZerologOutputType string

// Supported zerolog output destination kinds.
const (
	ZerologOutputTypeConsole ZerologOutputType = "console"
	ZerologOutputTypeFile    ZerologOutputType = "file"
)

// ZerologConsoleTarget selects the standard stream for console output.
type ZerologConsoleTarget string

// Supported console output streams for zerolog.
const (
	ZerologConsoleTargetStdout ZerologConsoleTarget = "stdout"
	ZerologConsoleTargetStderr ZerologConsoleTarget = "stderr"
)

// ZerologOutputConfig configures a single output destination.
type ZerologOutputConfig struct {
	Type         ZerologOutputType    `yaml:"type"`
	Level        ZerologLevel         `yaml:"level"`
	Pretty       bool                 `yaml:"pretty"`
	NoColor      bool                 `yaml:"no_color"`
	TimeFormat   string               `yaml:"time_format"`
	PartsOrder   []string             `yaml:"parts_order"`
	PartsExclude []string             `yaml:"parts_exclude"`
	Target       ZerologConsoleTarget `yaml:"target"`
	Path         string               `yaml:"path"`
}

// ZerologConfig is the top-level zerolog configuration block.
type ZerologConfig struct {
	Level      ZerologLevel          `yaml:"level"`
	Caller     bool                  `yaml:"caller"`
	CallerSkip int                   `yaml:"caller_skip"`
	Timestamp  bool                  `yaml:"timestamp"`
	TimeFormat string                `yaml:"time_format"`
	TimeUTC    bool                  `yaml:"time_utc"`
	Fields     map[string]string     `yaml:"fields"`
	Outputs    []ZerologOutputConfig `yaml:"outputs" validate:"dive"`
}
