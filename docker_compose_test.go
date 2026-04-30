package main

import (
	"os"
	"strings"
	"testing"
)

func TestRepositoryComposeUsesProjectDirForDefaultDataMounts(t *testing.T) {
	data, err := os.ReadFile("docker-compose.yml")
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"${SUPER_CLIPROXY_CONFIG_PATH:-${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/config.yaml}:/SuperCliProxy/config.yaml",
		"${SUPER_CLIPROXY_AUTH_PATH:-${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/auths}:/root/.super-cliproxy-api",
		"${SUPER_CLIPROXY_LOG_PATH:-${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/logs}:/SuperCliProxy/logs",
		"${SUPER_CLIPROXY_DATA_PATH:-${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/data}:/SuperCliProxy/data",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("docker-compose.yml missing %q", want)
		}
	}
}

func TestRepositoryComposeMirrorsDeploymentFilesAtProjectDirInUpdater(t *testing.T) {
	data, err := os.ReadFile("docker-compose.yml")
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"SUPERCLIPROXY_PROJECT_DIR: ${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}",
		"SUPERCLIPROXY_COMPOSE_FILE: ${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/docker-compose.yml",
		"SUPERCLIPROXY_ENV_FILE: ${SUPERCLIPROXY_ENV_FILE:-${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/.env}",
		"./docker-compose.yml:${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/docker-compose.yml:ro",
		"./.env:${SUPERCLIPROXY_PROJECT_DIR:-${PWD:-.}}/.env",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("docker-compose.yml updater config missing %q", want)
		}
	}

	for _, forbidden := range []string{
		"/workspace/docker-compose.yml",
		"/workspace/.env",
	} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("docker-compose.yml still contains updater /workspace path %q", forbidden)
		}
	}
}
