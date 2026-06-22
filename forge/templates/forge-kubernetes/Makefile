# Makefile for the forge-kubernetes template.
# Usage:
#   make push CODER_URL=https://coder.example.com CODER_TOKEN=<token>
#   make validate

TEMPLATE_NAME  ?= forge-kubernetes
TEMPLATE_DIR   := $(dir $(realpath $(firstword $(MAKEFILE_LIST))))
CODER          ?= coder

.PHONY: push validate lint test

## push: Push the template to a Coder deployment.
## Requires: CODER_URL, CODER_TOKEN environment variables.
push:
	@if [ -z "$(CODER_URL)" ]; then echo "CODER_URL is required"; exit 1; fi
	@if [ -z "$(CODER_TOKEN)" ]; then echo "CODER_TOKEN is required"; exit 1; fi
	$(CODER) templates push $(TEMPLATE_NAME) \
		--directory $(TEMPLATE_DIR) \
		--yes \
		--message "Forge automated push from CI"

## validate: Validate Terraform configuration without pushing.
validate:
	terraform -chdir=$(TEMPLATE_DIR) init -backend=false
	terraform -chdir=$(TEMPLATE_DIR) validate

## lint: Run shellcheck on shell scripts.
lint:
	shellcheck $(TEMPLATE_DIR)/scripts/startup.sh || true
	shellcheck $(TEMPLATE_DIR)/scripts/atomic-cursor || true

## test: Run bats tests for startup.sh.
test:
	bats $(TEMPLATE_DIR)/tests/startup_test.bats
