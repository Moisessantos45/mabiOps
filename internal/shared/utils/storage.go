package utils

import (
	"fmt"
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

func PathFolderScript(name string) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if !validIDPattern.MatchString(base) || (ext != "" && !validExtPattern.MatchString(ext)) {
		return "", fmt.Errorf("invalid script name: %s", name)
	}

	appDir, err := AppDir()
	if err != nil {
		return "", err
	}

	scriptsDir := filepath.Join(appDir, "scripts")
	scriptPath := filepath.Join(scriptsDir, name)

	return scriptPath, nil
}
