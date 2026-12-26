// Package logging builds the zerolog console logger used across agentctl.
package logging

import (
	"io"
	"os"
	"strings"

	"github.com/rs/zerolog"
)

// New builds a console-format zerolog logger writing to w. Level comes from
// AGENTCTL_LOG (debug/info/warn/error); AGENTCTL_DEBUG=1 maps to debug; the
// default is info.
func New(w io.Writer) zerolog.Logger {
	level := zerolog.InfoLevel
	switch strings.ToLower(os.Getenv("AGENTCTL_LOG")) {
	case "debug":
		level = zerolog.DebugLevel
	case "warn":
		level = zerolog.WarnLevel
	case "error":
		level = zerolog.ErrorLevel
	}
	if os.Getenv("AGENTCTL_DEBUG") != "" {
		level = zerolog.DebugLevel
	}
	console := zerolog.ConsoleWriter{
		Out:        w,
		NoColor:    os.Getenv("NO_COLOR") != "",
		PartsOrder: []string{zerolog.LevelFieldName, zerolog.MessageFieldName},
	}
	return zerolog.New(console).Level(level)
}
