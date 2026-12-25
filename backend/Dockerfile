FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /afro . && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /afro /afro
COPY --from=build --chown=65532:65532 /data /data
ENV DATABASE_PATH=/data/afro.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/afro"]
