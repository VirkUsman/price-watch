FROM golang:1.23 AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/pricewatchd ./cmd/pricewatchd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pricewatchd /pricewatchd
EXPOSE 8080
ENTRYPOINT ["/pricewatchd", "-addr", "0.0.0.0:8080"]
