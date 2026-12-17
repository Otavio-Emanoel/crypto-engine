package pkg

import (
	"log"
	"os"
)

const (
	DEBUG = iota
	INFO
	WARN
	ERROR
	VERBOSE
)

var (
	LogLevel = INFO
	logger   = log.New(os.Stdout, "", log.LstdFlags)
)

// SetLogLevel configures the global log verbosity threshold.
func SetLogLevel(level int) {
	LogLevel = level
}

func LogD(format string, v ...any) {
	if LogLevel >= DEBUG {
		logger.Printf("[DEBUG] "+format, v...)
	}
}

func LogI(format string, v ...any) {
	if LogLevel >= INFO {
		logger.Printf("[INFO] "+format, v...)
	}
}

func LogW(format string, v ...any) {
	if LogLevel >= WARN {
		logger.Printf("[WARN] "+format, v...)
	}
}

func LogE(format string, v ...any) {
	if LogLevel >= ERROR {
		logger.Printf("[ERROR] "+format, v...)
	}
}

func LogV(format string, v ...any) {
	if LogLevel >= VERBOSE {
		logger.Printf("[VERBOSE] "+format, v...)
	}
}
