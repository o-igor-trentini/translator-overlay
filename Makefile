# Cada arquivo em make/ cuida de uma área. `make help` lista os alvos.
include make/*.mk

.DEFAULT_GOAL := help

.PHONY: help
help:
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'
