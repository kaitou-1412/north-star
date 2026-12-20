BIN := bin/north-star

.PHONY: build web run test vet clean

build: web ## Build the UI and the Go binary
	go build -o $(BIN) ./cmd/north-star

web:
	cd web && pnpm install --frozen-lockfile && pnpm build && touch dist/.gitkeep

run: build ## Build and run on http://127.0.0.1:7474
	./$(BIN) serve

test:
	go test ./...

vet:
	go vet ./...
	cd web && pnpm typecheck

clean:
	rm -rf bin web/dist/assets web/dist/index.html
