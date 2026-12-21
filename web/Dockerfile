# syntax=docker/dockerfile:1
FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-fund --no-audit

FROM node:24-alpine AS build
WORKDIR /app
ARG APP_VERSION=dev
ENV NEXT_TELEMETRY_DISABLED=1 NEXT_PUBLIC_APP_VERSION=${APP_VERSION}
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:24-alpine AS run
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=8080 HOSTNAME=0.0.0.0
# Pick up fixed OS packages (busybox, openssl, ...) published since the base image was built; scanners fail on fixable HIGH CVEs.
RUN apk upgrade --no-cache
# The runtime only runs `node server.js`. npm and yarn ship their own copy of `tar` and other tooling that scanners flag
# (and that an attacker could use), so remove them from the final image.
RUN rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /opt/yarn-*
# Standalone output contains only the files the server needs (no dev dependencies, no source).
COPY --from=build --chown=65532:65532 /app/.next/standalone ./
COPY --from=build --chown=65532:65532 /app/.next/static ./.next/static
USER 65532:65532
EXPOSE 8080
CMD ["node", "server.js"]
