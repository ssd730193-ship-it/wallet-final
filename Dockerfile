FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /wallet ./cmd/wallet

FROM alpine:3.24
COPY --from=build /wallet /usr/local/bin/wallet
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["wallet"]
