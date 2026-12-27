FROM node:22-trixie

# mpd and ffmpeg: the tests run PhonieGo against a real MPD and generate small
# music files. This is Debian's MPD, not the slim one that runs on the box.
RUN apt-get update && apt-get install -y --no-install-recommends \
  git \
  curl \
  jq \
  mpd \
  ffmpeg \
  && rm -rf /var/lib/apt/lists/*

COPY --from=golang:1.27-trixie /usr/local/go /usr/local/go

# Build-args for UID/GID alignment: sandcastle docker build-image
# defaults these to the host user's UID/GID so image-built files
# and bind-mounted files share an owner without runtime chown.
ARG AGENT_UID=1000
ARG AGENT_GID=1000

# Rename the base image's "node" user to "agent" and align UID/GID.
RUN groupmod -o -g $AGENT_GID node && usermod -o -u $AGENT_UID -g $AGENT_GID -d /home/agent -m -l agent node
USER ${AGENT_UID}:${AGENT_GID}

# Install Claude Code CLI
RUN curl -fsSL https://claude.ai/install.sh | bash

ENV PATH="/home/agent/.local/bin:/home/agent/go/bin:/usr/local/go/bin:$PATH"
# One compile job at a time: the owner's laptop overheats under load.
ENV GOFLAGS=-p=1

WORKDIR /home/agent

# Sandcastle bind-mounts the git worktree at /home/agent/workspace and works
# there; the container itself only has to stay up.
ENTRYPOINT ["sleep", "infinity"]
