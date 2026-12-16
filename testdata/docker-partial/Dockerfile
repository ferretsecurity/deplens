ARG RELEASE
FROM registry.example.org/team/build:${RELEASE}-slim AS build
ENV {{{.}}}
RUN apt-get update && apt-get install -y curl {{#packages}}{{{.}}} {{/packages}}
FROM scratch
COPY --from=build /out /out
