package utils

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	validIDPattern  = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	validExtPattern = regexp.MustCompile(`^\.[a-zA-Z0-9]+$`)
)

func AppDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		dir, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return dir, nil
	}

	dir := filepath.Dir(exe)
	if strings.Contains(dir, "go-build") {
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return dir, nil
}
