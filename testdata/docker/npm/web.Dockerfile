FROM node:22 AS builder
RUN corepack enable && corepack prepare pnpm@9.15.4 --activate
RUN apt-get install -y curl && npm install @anthropic-ai/sandbox-runtime esbuild@0.25.10
FROM nginx:alpine
COPY --from=busybox:1 /bin/busybox /bin/busybox
