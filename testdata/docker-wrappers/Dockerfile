FROM scratch
RUN env DEBIAN_FRONTEND=noninteractive apt-get install --yes git && \
    eatmydata apt-get install --no-install-recommends -y curl
RUN chronic apt-get -qq install -y g++
