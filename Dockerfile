FROM golang:1.27.5-trixie as builder

WORKDIR /app

COPY ["./go.mod", "./go.sum", "./"]

RUN go mod download

COPY ./ ./

RUN go build -o dutil .

FROM gcr.io/distroless/base-debian13

COPY --from=builder /app/dutil /
ENTRYPOINT ["/dutil"]
