FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod .
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/geofencing .
FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /out/geofencing /app/geofencing
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/app/geofencing"]
