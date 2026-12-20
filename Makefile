BIN := bin/north-star

.PHONY: build web run test vet clean agent agent-remove restart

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

agent: build ## Start North Star at login with launchd (macOS) and restart it if it crashes
	scripts/agent.sh install

agent-remove: ## Stop starting North Star at login
	scripts/agent.sh remove

restart: ## Restart the launchd copy, e.g. after make build
	launchctl kickstart -k gui/$$(id -u)/com.github.kaitou-1412.north-star
