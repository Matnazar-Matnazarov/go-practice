# Kun 40: Multi-stage Dockerfile — kichik va xavfsiz image.
#
# 1-bosqich (build): Go kompilyatori bor katta image'da binarni yig'amiz.
# 2-bosqich (run):   faqat tayyor binar — kompilyator, shell, paket menejeri YO'Q.
# Natija: ~1 GB emas, ~10 MB image va hujum uchun juda kichik "sirt".
#
#   docker build -t shortener .
#   docker run --rm -p 8080:8080 -e BASE_URL=http://localhost:8080 shortener

# ---------- 1-bosqich: build ----------
FROM golang:1.26-alpine AS build
WORKDIR /src

# Avval faqat go.mod — bog'liqliklar o'zgarmasa, Docker bu qatlamni keshdan oladi (tezroq build).
COPY go.mod ./
RUN go mod download

# Keyin qolgan kod.
COPY . .

# CGO_ENABLED=0 — C kutubxonalarisiz, to'liq statik binar (scratch/distroless'da ishlashi uchun shart).
# -trimpath    — binar ichidan kompyuteringizdagi fayl yo'llarini olib tashlaydi.
# -ldflags="-s -w" — debug ma'lumotlarini olib tashlaydi: binar kichikroq.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /shortener .

# ---------- 2-bosqich: run ----------
# distroless/static — faqat CA sertifikatlar, vaqt zonalari va /etc/passwd. Shell ham yo'q.
# :nonroot — root EMAS foydalanuvchi bilan ishlaydi (xavfsizlik).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /shortener /shortener
EXPOSE 8080
ENTRYPOINT ["/shortener"]
