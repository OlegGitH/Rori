FROM node:24.8-alpine
WORKDIR /app
COPY --chown=node:node index.html styles.css data.js app.js workspace.mjs server.mjs ./
USER node
ENV PORT=3200 HOST=0.0.0.0
EXPOSE 3200
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -q --spider http://127.0.0.1:3200/health || exit 1
CMD ["node", "server.mjs"]
