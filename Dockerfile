# ---- build stage ----
FROM golang:1.22-alpine AS build
WORKDIR /src

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nmea-event-router ./cmd/server

# ---- runtime stage ----
FROM scratch
COPY --from=build /out/nmea-event-router /nmea-event-router

EXPOSE 8080
ENTRYPOINT ["/nmea-event-router"]
