#!/bin/sh

# Match config.Load's default; container images set SERVER_PORT=8080.
PORT="${SERVER_PORT:-25600}"

# Check for .env file in the working directory
if [ -f .env ]; then
    # Extract SERVER_PORT from .env
    # Handles simple cases: SERVER_PORT=1234, SERVER_PORT="1234", SERVER_PORT='1234'
    ENV_PORT=$(grep -E '^SERVER_PORT=' .env | cut -d '=' -f2 | tr -d '"' | tr -d "'" | tr -d '\r\n')
    if [ -n "$ENV_PORT" ]; then
        PORT="$ENV_PORT"
    fi
fi

# The health route accepts GET; GNU wget --spider sends HEAD.
wget --no-verbose --tries=1 --output-document=/dev/null "http://localhost:$PORT/health" || exit 1
