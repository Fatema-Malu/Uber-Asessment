# The frontend is prebuilt into web/dist and committed, so only Go is needed here.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/server /app/server
COPY data /app/data
ENV PORT=8080 DATA_DIR=/app/data
EXPOSE 8080
CMD ["/app/server"]
