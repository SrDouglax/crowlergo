#!/bin/bash

# Build the crowlergo binary
go build -o crowlergo cmd/crowler/main.go

# Make the binary executable
chmod +x crowlergo

# Print build success message
echo "crowlergo built successfully!"

