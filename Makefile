.DEFAULT_GOAL := check
.PHONY: check test web-install web-test web-build run

check: test web-test
	go -C app run ../harness/tools/archcheck/main.go

test:
	go test ./app/... ./internal/... ./harness/...

web-install:
	npm --prefix web ci

web-test:
	npm --prefix web test
	cd web && ./node_modules/.bin/tsc --noEmit

web-build:
	npm --prefix web run build

run:
	go -C app run . -migrate -web ../web/dist
