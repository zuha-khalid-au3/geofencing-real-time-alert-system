package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestSlicePage(t *testing.T) {
	in := []int{1, 2, 3, 4, 5}
	got := SlicePage(in, 2, 2)
	if len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("unexpected page: %#v", got)
	}
}

func TestPageParams(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?limit=10&offset=5", nil)
	limit, offset := PageParams(r, 50)
	if limit != 10 || offset != 5 {
		t.Fatalf("got limit=%d offset=%d", limit, offset)
	}
}
