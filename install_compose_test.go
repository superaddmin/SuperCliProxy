package main

import (
	"os"
	"strings"
	"testing"
)

func TestInstallEnvProvidesHostAbsoluteBindPaths(t *testing.T) {
	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"SUPER_CLIPROXY_CONFIG_PATH=${INSTALL_DIR}/config.yaml",
		"SUPER_CLIPROXY_AUTH_PATH=${INSTALL_DIR}/auths",
		"SUPER_CLIPROXY_LOG_PATH=${INSTALL_DIR}/logs",
		"SUPER_CLIPROXY_DATA_PATH=${INSTALL_DIR}/data",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("install.sh missing %q", want)
		}
	}
}

func TestInstallComposeUsesHostPathVariablesForDataMounts(t *testing.T) {
	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"${SUPER_CLIPROXY_CONFIG_PATH}:/SuperCliProxy/config.yaml",
		"${SUPER_CLIPROXY_AUTH_PATH}:/root/.super-cliproxy-api",
		"${SUPER_CLIPROXY_LOG_PATH}:/SuperCliProxy/logs",
		"${SUPER_CLIPROXY_DATA_PATH}:/SuperCliProxy/data",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("install.sh generated compose missing %q", want)
		}
	}

	for _, forbidden := range []string{
		"./config.yaml:/SuperCliProxy/config.yaml",
		"./auths:/root/.super-cliproxy-api",
		"./logs:/SuperCliProxy/logs",
		"./data:/SuperCliProxy/data",
	} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("install.sh generated compose still contains relative bind mount %q", forbidden)
		}
	}
}

func TestInstallComposeMirrorsDeploymentFilesAtHostPathInUpdater(t *testing.T) {
	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"SUPERCLIPROXY_COMPOSE_FILE: ${SUPERCLIPROXY_INSTALL_DIR}/docker-compose.yml",
		"SUPERCLIPROXY_ENV_FILE: ${SUPERCLIPROXY_INSTALL_DIR}/.env",
		"./docker-compose.yml:${SUPERCLIPROXY_INSTALL_DIR}/docker-compose.yml:ro",
		"./.env:${SUPERCLIPROXY_INSTALL_DIR}/.env",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("install.sh generated updater compose missing %q", want)
		}
	}

	for _, forbidden := range []string{
		"SUPERCLIPROXY_COMPOSE_FILE: /workspace/docker-compose.yml",
		"SUPERCLIPROXY_ENV_FILE: /workspace/.env",
		"./docker-compose.yml:/workspace/docker-compose.yml:ro",
		"./.env:/workspace/.env",
	} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("install.sh generated updater compose still contains /workspace mapping %q", forbidden)
		}
	}
}
