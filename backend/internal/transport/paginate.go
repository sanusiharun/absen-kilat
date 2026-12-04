package transport

import (
	"net/http"
	"strconv"
)

const maxPageLimit = 500

// paginate memotong daftar menurut ?limit=&offset= dan mengembalikan jumlah
// sebelum dipotong. Tanpa limit yang valid daftar dikembalikan utuh, sehingga
// pemanggil lama tidak berubah perilakunya.
// ponytail: dipotong di memori; pindahkan ke LIMIT/OFFSET SQL bila daftar membesar.
func paginate[T any](r *http.Request, items []T) ([]T, int) {
	total := len(items)
	q := r.URL.Query()
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		items = items[min(n, total):]
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		items = items[:min(n, maxPageLimit, len(items))]
	}
	return items, total
}

// listBody menyusun body respons daftar: {<key>: halaman, "total": n}.
func listBody[T any](r *http.Request, key string, items []T) map[string]any {
	page, total := paginate(r, items)
	return map[string]any{key: page, "total": total}
}
