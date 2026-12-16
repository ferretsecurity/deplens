FROM debian:bookworm
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get install -y jq=${JQ_VERSION} 'curl=7.88.*'
RUN apt-get install clang-$LLVM_VER cmake
RUN sudo -E DEBIAN_FRONTEND=noninteractive apt-get install -y git=1:2.*
