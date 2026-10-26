FROM node:24.8-alpine AS dependencies
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:24.8-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=dependencies /app/node_modules ./node_modules
COPY src ./src
COPY radar ./radar
COPY shared ./shared
WORKDIR /app/radar
RUN ../node_modules/.bin/next build

FROM node:24.8-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3100 HOSTNAME=0.0.0.0
COPY --from=build --chown=node:node /app/radar/.next/standalone ./
COPY --from=build --chown=node:node /app/radar/.next/static ./radar/.next/static
WORKDIR /app/radar
USER node
EXPOSE 3100
CMD ["node", "server.js"]
