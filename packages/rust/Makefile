.PHONY: sync test

# Copy the shared provider data from packages/spec so the crate publishes standalone.
sync:
	cp ../spec/data.json data/data.json

test:
	cargo test
