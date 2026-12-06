TFPLUGINDOCS := go tool -modfile=tools/go.mod tfplugindocs

.PHONY: build test testacc lint docs

build:
	go build ./...

# Unit tests. Acceptance tests skip themselves unless TF_ACC is set.
test:
	go test ./...

# Acceptance tests against a new PBS in Docker (testacc/run.sh).
testacc:
	testacc/run.sh

lint:
	golangci-lint run

# Regenerates docs/index.md, docs/resources and docs/data-sources from the schema,
# templates/ and examples/.
docs:
	terraform fmt -recursive examples/
	$(TFPLUGINDOCS) generate --provider-name pbs
	$(TFPLUGINDOCS) validate --provider-name pbs
