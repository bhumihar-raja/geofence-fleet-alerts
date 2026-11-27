# ---- build -----------------------------------------------------------------
FROM node:20-alpine AS build

# Vite inlines VITE_* at build time, so the API location is a build argument
# rather than a runtime environment variable.
ARG VITE_API_BASE_URL=http://localhost:8080
ARG VITE_WS_URL=ws://localhost:8080/ws/alerts
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL
ENV VITE_WS_URL=$VITE_WS_URL

WORKDIR /app

COPY package.json ./
RUN npm install

COPY . .
RUN npm run build

# ---- serve -----------------------------------------------------------------
FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
