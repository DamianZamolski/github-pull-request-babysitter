package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func expandTemplate(text string, values map[string]string) string {
	for key, value := range values {
		text = strings.ReplaceAll(text, "{{"+key+"}}", value)
	}
	return text
}

func expandArgv(argv []string, values map[string]string) []string {
	expanded := make([]string, len(argv))
	for i, argument := range argv {
		expanded[i] = expandTemplate(argument, values)
	}
	return expanded
}

func runArgv(argv []string, values map[string]string) (string, Error) {
	expanded := expandArgv(argv, values)
	if len(expanded) == 0 {
		return "", fmt.Errorf("empty command")
	}
	output, error := exec.Command(expanded[0], expanded[1:]...).Output()
	return string(output), error
}

func describeArgv(argv []string, values map[string]string) string {
	return strings.Join(expandArgv(argv, values), " ")
}
