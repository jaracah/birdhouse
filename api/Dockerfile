# Birdhouse API image, built by jaracah.gcp's reusable deploy-cloudrun.yml
# (`docker build --build-arg APP=api` from this directory) and run on Cloud Run.
FROM golang:1.24-alpine AS build
ARG APP=api
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/${APP}

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /app/server
COPY config/config.prod.json /app/config/config.prod.json
ENV CONFIG_PATH=/app/config/config.prod.json
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]
