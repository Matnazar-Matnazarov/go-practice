// Bu fayl iteratorlarning eng katta FOYDASINI ko'rsatadi: murakkab ma'lumot tuzilmasini aylanib chiqish.
//
// Binar qidiruv daraxtini (BST) tartib bilan aylanish — tabiiy ravishda REKURSIV.
// Iteratorsiz variantlar: (a) hamma elementni slice'ga yig'ish — xotira; (b) callback — break qilib bo'lmaydi;
// (c) qo'lda stack bilan "Next()" — murakkab. Iterator bilan — oddiy rekursiya + yield, va break ham ishlaydi!
package main

import (
	"cmp"  // cmp.Ordered — <, > bilan solishtiriladigan turlar cheklovi; cmp.Compare
	"iter" // iter.Seq
)

// node — daraxt tuguni. Chapda — kichiklar, o'ngda — kattalar.
type node[K cmp.Ordered] struct {
	key         K        // key — qiymat
	left, right *node[K] // left, right — bolalar (nil bo'lishi mumkin)
}

// Tree — generic binar qidiruv daraxti. K cmp.Ordered — faqat tartiblanadigan turlar: int, float64, string...
type Tree[K cmp.Ordered] struct {
	root *node[K] // root — ildiz
	size int      // size — elementlar soni
}

// Insert — qiymat qo'shadi. Takroriy qiymat e'tiborsiz qoldiriladi. Qo'shilgan bo'lsa true.
func (t *Tree[K]) Insert(key K) bool {
	// **node[K] — "pointerga pointer": qayerga yangi tugun qo'yish kerakligini ko'rsatadigan "joy".
	// Bu usul bilan root va bolalar uchun alohida if yozish shart emas.
	p := &t.root
	for *p != nil { // joy band ekan — pastga tushamiz
		switch c := cmp.Compare(key, (*p).key); {
		case c < 0: // kichik — chapga
			p = &(*p).left
		case c > 0: // katta — o'ngga
			p = &(*p).right
		default: // teng — allaqachon bor
			return false
		}
	}
	*p = &node[K]{key: key} // bo'sh joyga yangi tugun
	t.size++
	return true
}

// Len — elementlar soni.
func (t *Tree[K]) Len() int { return t.size }

// All — elementlarni O'SISH tartibida beradi (in-order: chap → o'zi → o'ng).
// Standart kutubxonadagi nomlash odati: All() — barcha elementlar iteratori (slices.All, maps.All kabi).
func (t *Tree[K]) All() iter.Seq[K] {
	return func(yield func(K) bool) {
		t.root.walk(yield) // rekursiv aylanishni boshlaymiz
	}
}

// walk — rekursiv in-order aylanish. false qaytarsa — "to'xta" signali yuqoriga uzatiladi.
// n nil bo'lsa ham metodni chaqirish mumkin (pointer receiver nil'ni tekshiradi).
func (n *node[K]) walk(yield func(K) bool) bool {
	if n == nil { // bo'sh daraxt / barg ostida — davom etaveramiz
		return true
	}
	// && — "qisqa tutashuv" (short-circuit): chap tomon false bo'lsa, o'ng tomon UMUMAN bajarilmaydi.
	// Shu tufayli break bo'lganda qolgan tugunlarga tegmaymiz.
	return n.left.walk(yield) && yield(n.key) && n.right.walk(yield)
}

// Backward — kamayish tartibida (o'ng → o'zi → chap).
func (t *Tree[K]) Backward() iter.Seq[K] {
	return func(yield func(K) bool) {
		t.root.walkBackward(yield)
	}
}

// walkBackward — teskari in-order.
func (n *node[K]) walkBackward(yield func(K) bool) bool {
	if n == nil {
		return true
	}
	return n.right.walkBackward(yield) && yield(n.key) && n.left.walkBackward(yield)
}
