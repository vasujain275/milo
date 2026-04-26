package agent

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

func marshalToolResultYAML(v any) (string, error) {
	payload, err := yaml.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal tool result yaml: %w", err)
	}
	return string(payload), nil
}
