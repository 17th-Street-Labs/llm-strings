.PHONY: sync test

# Copy the shared provider data from packages/spec so the module publishes standalone.
sync:
	cp ../spec/data.json data/data.json

test:
	go test ./...
