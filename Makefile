.PHONY: all build clean deploy

BINARY=cardgames-server
DEPLOY_DIR=/opt/cardgames
SYSTEMD_SERVICE=cardgames.service

all: build

build:
	go build -o $(BINARY) ./cmd/server

clean:
	rm -f $(BINARY)

# Note: deploy target assumes it is being run with appropriate permissions (e.g., sudo)
# on the target Proxmox VM.
deploy: build
	mkdir -p $(DEPLOY_DIR)/data
	mkdir -p $(DEPLOY_DIR)/certs
	
	# Copy binary and static web files
	cp $(BINARY) $(DEPLOY_DIR)/
	cp -r web $(DEPLOY_DIR)/
	
	# Copy config ONLY if it doesn't exist (don't overwrite production config)
	if [ ! -f $(DEPLOY_DIR)/config.yaml ]; then \
		cp config.yaml $(DEPLOY_DIR)/; \
	fi
	
	# Copy systemd service and reload
	cp $(SYSTEMD_SERVICE) /etc/systemd/system/
	systemctl daemon-reload
	systemctl enable $(SYSTEMD_SERVICE)
	systemctl restart $(SYSTEMD_SERVICE)
	
	@echo "Deployment complete! Check status with: systemctl status $(SYSTEMD_SERVICE)"
