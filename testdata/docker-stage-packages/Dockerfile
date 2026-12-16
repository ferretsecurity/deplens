FROM debian AS base-amd64
ENV RELEASE 1.0-1
ENV TOOL tool-amd64=${RELEASE}
FROM debian AS base-arm64
ENV RELEASE=1.1-1
ENV TOOL=tool-arm64=${RELEASE}
FROM base-${TARGETARCH}
ARG TARGETARCH
RUN apt-get update && apt-get install -y ${TOOL} codec=${CODEC_VERSION}
