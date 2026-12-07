// Bu fayl text/template ni ko'rsatadi: HTML EMAS, oddiy matn (email, config fayl, kod generatsiya, CLI chiqishi).
//
// text/template va html/template SINTAKSISI BIR XIL. Farqi:
//   - text/template — hech narsani escape QILMAYDI ("<script>" shundayligicha chiqadi);
//   - html/template — kontekstga qarab escape qiladi (XSS dan himoya).
//
// QOIDA: HTML chiqarayotgan bo'lsangiz — FAQAT html/template!
package main

import (
	"io"            // io.Writer — natija istalgan joyga yozilishi uchun
	"text/template" // oddiy matnli shablonlar
	"time"          // time.Time
)

// OrderItem — buyurtmadagi bitta mahsulot.
type OrderItem struct {
	Name  string
	Qty   int
	Price int
}

// OrderEmail — email shabloniga beriladigan ma'lumot.
type OrderEmail struct {
	Customer  string
	OrderID   int
	CreatedAt time.Time
	Items     []OrderItem
	Discount  int
	Note      string // bo'sh bo'lsa {{with}} bloki chiqmaydi
	Express   bool
}

// Total — METOD ham shablondan chaqirilishi mumkin: {{.Total}}.
// Shablon avval shu nomli MAYDONNI, keyin shu nomli METODNI qidiradi.
func (o OrderEmail) Total() int {
	sum := 0
	for _, it := range o.Items {
		sum += it.Qty * it.Price
	}
	return sum - o.Discount
}

// emailTmpl — shablon dastur ishga tushganda BIR MARTA parse qilinadi.
// template.Must — parse xato bersa PANIC qiladi. Paket darajasidagi o'zgaruvchilar uchun odatiy usul:
// shablon kodning bir qismi, unda xato bo'lsa — dastur umuman ishga tushmasligi kerak.
//
// Zanjir (method chaining) — har qadam *Template qaytaradi:
//   - template.New("order_email.txt") — nom fayl nomi bilan BIR XIL (ParseFS shu nomga yozadi, Execute shuni bajaradi);
//   - .Funcs(funcMap)                  — funcs.go dagi upper, som, date, add (PARSE'dan OLDIN!);
//   - .ParseFS(content, ...)           — embed.FS ichidagi faylni o'qib, parse qiladi.
var emailTmpl = template.Must(
	template.New("order_email.txt").Funcs(funcMap).ParseFS(content, "templates/order_email.txt"),
)

// RenderOrderEmail — emailni w ga yozadi (os.Stdout, fayl, bytes.Buffer, SMTP...).
// io.Writer qabul qilish — funksiyani moslashuvchan va test qilinadigan qiladi.
func RenderOrderEmail(w io.Writer, data OrderEmail) error {
	return emailTmpl.Execute(w, data) // Execute — asosiy (nomi berilgan) shablonni bajaradi
}
