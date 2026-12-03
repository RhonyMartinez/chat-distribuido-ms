package proxy

import (
	"fmt"
	"net/url"
	"strings"

	"unichat/api-gateway/config"
)

func NewGroup(envName, fallback string) ([]*url.URL, error) {
	raw := config.Env(envName, fallback)
	targets := make([]*url.URL, 0)
	for _, address := range strings.Split(raw, ",") {
		target, err := url.Parse(strings.TrimSpace(address))
		if err != nil || target.Scheme == "" || target.Host == "" {
			return nil, fmt.Errorf("URL inválida %q", address)
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no hay destinos configurados")
	}
	return targets, nil
}
