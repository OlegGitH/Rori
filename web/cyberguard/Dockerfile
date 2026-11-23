FROM node:24.22.1-alpine@sha256:06d7adf3e0ef61a13f1d28682726366f97a15aa1888c934d3ecec86c33918b53
WORKDIR /app
COPY --chown=node:node index.html login.html styles.css app.js server.mjs ./
USER node
ENV PORT=3900 HOST=0.0.0.0
EXPOSE 3900
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -q --spider http://127.0.0.1:3900/health || exit 1
CMD ["node", "server.mjs"]
