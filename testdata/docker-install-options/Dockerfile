FROM scratch
SHELL ["/bin/bash", "--login", "-ceuo", "pipefail"]
RUN apt-get install --mark-auto ./cache/*.deb jq
RUN tools() { apt-get install --show-progress git; }; tools
RUN apk --no-cache add -f --progress curl
