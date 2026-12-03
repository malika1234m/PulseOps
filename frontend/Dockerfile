FROM node:24-alpine AS build
WORKDIR /src
COPY . .
RUN --mount=type=tmpfs,target=/src/node_modules --mount=type=tmpfs,target=/root/.npm npm ci && npm run build

FROM nginxinc/nginx-unprivileged:1.28-alpine
COPY --chmod=644 nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8080
