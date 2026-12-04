ARG NODE_VERSION=22

# dev: Vite dev server with hot reload; compose mounts ./frontend over /frontend
FROM node:${NODE_VERSION}-alpine AS dev
WORKDIR /frontend
COPY package.json package-lock.json ./
COPY shared/package.json ./shared/package.json
COPY website/package.json ./website/package.json
COPY app/package.json ./app/package.json
RUN npm ci
COPY shared ./shared
COPY app ./app

WORKDIR /frontend/app
EXPOSE 5174
CMD ["npm", "run", "dev", "--", "--host"]
