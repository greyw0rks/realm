FROM node:22.23.4-bookworm-slim AS build
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN corepack enable && pnpm install --frozen-lockfile
COPY next.config.ts next-env.d.ts tsconfig.json ./
COPY app ./app
COPY kit/catalog.json ./kit/catalog.json
COPY sdk/typescript ./sdk/typescript
COPY public ./public
ENV NEXT_TELEMETRY_DISABLED=1 REALM_STANDALONE=1 REALM_API_URL=http://api:7071 NEXT_PUBLIC_REALM_DEFAULT_WORKSPACE=live
RUN pnpm build

FROM node:22.23.4-bookworm-slim
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000 REALM_API_URL=http://api:7071
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public
COPY --chown=node:node contracts/p ./contracts/p
USER node
EXPOSE 3000
CMD ["node", "server.js"]
