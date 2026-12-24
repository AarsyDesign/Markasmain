FROM golang:1.21-alpine AS build
WORKDIR /src
COPY go.mod main.go account.go username.go submit.go saran.go index.html basecamp.html detail.html detail-builder.html submit.html submit-page.html cover-dua-markas.jpg cover-delta-muara.jpg cover-mini-bos.jpg preview-lembah.jpg preview-delta.jpg skill-icons.webp lb-icons.png mode-solo.webp mode-matchmaking.webp mode-custom.webp logo-markas-main.png logo-markas-main-192.png og-preview.jpg favicon.ico manifest.webmanifest sw.js atlas.png.b64 ./
RUN base64 -d atlas.png.b64 > atlas.png \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /game .

FROM scratch
COPY --from=build /game /game
EXPOSE 8105
ENTRYPOINT ["/game"]
