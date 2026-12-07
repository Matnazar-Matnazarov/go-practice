package domain // test domain paketining ICHIDA — private narsalarga ham kira oladi

import (
	"errors"  // errors.As
	"strings" // strings.Repeat — uzun nom yasash uchun
	"testing"
)

// TestBookValidate — har bir qoidani alohida holat bilan tekshiramiz.
func TestBookValidate(t *testing.T) {
	valid := Book{Title: "Go", Author: "Rob Pike", Year: 2012} // to'g'ri kitob — "asos"

	tests := []struct {
		name      string
		modify    func(b *Book) // modify — asosiy kitobni buzadigan funksiya (nil bo'lsa — o'zgartirmaydi)
		wantField string        // wantField — qaysi maydonda xato kutilyapti ("" — xato kutilmaydi)
	}{
		{"to'g'ri kitob", nil, ""},
		{"bo'sh nom", func(b *Book) { b.Title = "   " }, "title"},
		{"juda uzun nom", func(b *Book) { b.Title = strings.Repeat("a", MaxTitleLen+1) }, "title"},
		{"200 harfli unicode nom — ruxsat", func(b *Book) { b.Title = strings.Repeat("ö", MaxTitleLen) }, ""}, // 400 bayt, lekin 200 harf
		{"muallifsiz", func(b *Book) { b.Author = "" }, "author"},
		{"juda eski", func(b *Book) { b.Year = MinYear - 1 }, "year"},
		{"kelajakdan", func(b *Book) { b.Year = MaxYear + 1 }, "year"},
		{"chegara: MinYear", func(b *Book) { b.Year = MinYear }, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := valid // struct NUSXALANADI — har subtest o'z nusxasi bilan ishlaydi
			if tc.modify != nil {
				tc.modify(&b) // &b — nusxaning manzili, modify uni o'zgartiradi
			}

			err := b.Validate()

			if tc.wantField == "" { // xato kutilmayapti
				if err != nil {
					t.Fatalf("kutilmagan xato: %v", err)
				}
				return
			}

			var vErr *ValidationError // errors.As shu yerga yozadi
			if !errors.As(err, &vErr) {
				t.Fatalf("ValidationError kutilgan edi, keldi: %v", err)
			}
			if vErr.Field != tc.wantField {
				t.Errorf("Field = %q, want %q", vErr.Field, tc.wantField)
			}
		})
	}
}
