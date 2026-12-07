// Bu fayl katta matn chiqaradigan funksiyani ko'rsatadi.
// Bunday funksiyalarni "golden file" testlari bilan tekshirish qulay:
// kutilgan natija testdata/report.golden faylida saqlanadi.
package main

import (
	"fmt"     // fmt.Fprintf — formatlangan matnni istalgan Writer ga yozish uchun
	"strings" // strings.Builder va strings.Repeat uchun
)

// Sale — bitta sotuv yozuvi.
type Sale struct {
	Product string  // Product — mahsulot nomi
	Qty     int     // Qty — nechta sotilgani (quantity)
	Price   float64 // Price — bitta mahsulot narxi
}

// RenderReport — sotuvlar ro'yxatidan chiroyli jadval-hisobot yasaydi.
func RenderReport(title string, sales []Sale) string {
	var b strings.Builder // b — matn yig'uvchi; strings.Builder io.Writer interfeysini bajaradi

	// Sarlavha va uning ostiga chiziq. strings.Repeat("=", n) — "=" ni n marta takrorlaydi.
	fmt.Fprintf(&b, "%s\n%s\n", title, strings.Repeat("=", len(title)))

	// Ustun nomlari. Format belgilarining ma'nosi:
	//   %-12s — string, 12 belgilik joyda CHAPGA tekislangan ('-' chapga degani)
	//   %5s   — string, 5 belgilik joyda o'ngga tekislangan
	//   %10s  — string, 10 belgilik joyda o'ngga tekislangan
	fmt.Fprintf(&b, "%-12s %5s %10s\n", "Mahsulot", "Soni", "Jami")

	var total float64 // total — umumiy summa. Nol qiymati 0.0, shuning uchun = 0 yozish shart emas.

	// Har bir sotuvni bitta qator qilib yozamiz.
	for _, s := range sales {
		sum := float64(s.Qty) * s.Price // int ni float64 ga aniq o'tkazamiz: Go'da avtomatik o'tkazish YO'Q
		total += sum                    // umumiy summaga qo'shamiz
		// %5d — butun son, 5 belgi; %10.2f — kasr son, 10 belgi, verguldan keyin 2 xona
		fmt.Fprintf(&b, "%-12s %5d %10.2f\n", s.Product, s.Qty, sum)
	}

	// Pastki chiziq va jami summa.
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 29))  // 29 = 12 + 1 + 5 + 1 + 10 (ustunlar kengligi)
	fmt.Fprintf(&b, "%-18s %10.2f\n", "JAMI:", total) // 18 = 12 + 1 + 5

	return b.String() // tayyor matnni qaytaramiz
}
