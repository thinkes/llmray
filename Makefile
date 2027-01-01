GO ?= go
BINARY := bin/llmray
WASM_DIR := dist/web

.PHONY: all build test wasm install-plugin clean

all: test build wasm

install-plugin: build
	@mkdir -p ~/.gemini/config/plugins/llmray/bin ~/.gemini/config/plugins/llmray/data
	@cp -R integrations/antigravity-plugin/* ~/.gemini/config/plugins/llmray/
	@cp $(BINARY) ~/.gemini/config/plugins/llmray/bin/llmray
	@chmod +x ~/.gemini/config/plugins/llmray/bin/llmray
	@if [ -f data/bank.v1.json.gz ]; then cp data/bank.v1.json.gz ~/.gemini/config/plugins/llmray/data/; fi
	@if [ -f data/bank.v1.json ]; then cp data/bank.v1.json ~/.gemini/config/plugins/llmray/data/; fi
	@echo "Installed LLMRay MCP App plugin into ~/.gemini/config/plugins/llmray/"

build:
	@mkdir -p bin
	$(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/llmray
	@echo "Built native single-file CLI: $(BINARY)"

test:
	$(GO) test -v ./...

wasm:
	@mkdir -p $(WASM_DIR)
	GOOS=js GOARCH=wasm $(GO) build -trimpath -ldflags="-s -w" -o $(WASM_DIR)/llmray.wasm ./cmd/wasm
	@cp web/index.html $(WASM_DIR)/index.html
	@if [ -f data/bank.v1.json.gz ]; then cp data/bank.v1.json.gz $(WASM_DIR)/bank.v1.json.gz; fi
	@WASM_JS=$$(find -L "$$($(GO) env GOROOT)" -name "wasm_exec.js" | head -n 1); \
	if [ -n "$$WASM_JS" ]; then cp "$$WASM_JS" $(WASM_DIR)/wasm_exec.js; fi
	@echo "Built serverless static WebAssembly bundle in $(WASM_DIR)/"

clean:
	rm -rf bin dist
