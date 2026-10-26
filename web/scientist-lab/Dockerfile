# Build context: repository root. Reuses the pinned shared web dependency lock.
FROM node:22.21.1-alpine AS dependencies
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
FROM dependencies AS build
WORKDIR /app/web/scientist-lab
ENV NEXT_TELEMETRY_DISABLED=1
COPY web/scientist-lab ./
RUN npm run build
FROM node:22.21.1-alpine AS runtime
WORKDIR /app/web/scientist-lab
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3600
COPY --from=build --chown=node:node /app/web/scientist-lab/.next/standalone /app/web
COPY --from=build --chown=node:node /app/web/scientist-lab/.next/static ./.next/static
COPY --from=build --chown=node:node /app/web/scientist-lab/public ./public
USER node
EXPOSE 3600
CMD ["node", "server.js"]
