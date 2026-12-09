# Build estático do PWA servido pelo nginx, que também faz proxy de /api para a API.
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
# O cache do npm fica num volume do BuildKit: quando o lockfile muda, baixa só o que mudou.
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
# O .tsbuildinfo do type-check fica num cache do BuildKit para o tsc reaproveitar entre builds.
RUN --mount=type=cache,target=/app/node_modules/.tmp npm run build

FROM nginx:1.27-alpine
COPY nginx/00-log.conf /etc/nginx/conf.d/00-log.conf
COPY nginx/headers.conf /etc/nginx/snippets/headers.conf
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
