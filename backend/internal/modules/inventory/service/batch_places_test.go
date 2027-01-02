package service

import (
	"fmt"
	"maps"
	"testing"
)

func TestBatchPlacesDrawTracksMovesAndStableTies(t *testing.T) {
	t.Parallel()
	at := batchPlace{"one", "v", "shop"}
	first := batchPlace{"one", "v", "a"}
	second := batchPlace{"one", "v", "b"}
	newer := batchPlace{"one", "v", "c"}
	places := &batchPlaces{
		units: map[batchPlace]float64{
			first: 3, second: 3, {"one", "other", "a"}: 10, {"two", "v", "a"}: 12,
		},
		changed: map[batchPlace]bool{},
		over:    map[string]map[string]float64{"p": {"shop": -5, "a": 5, "b": 5, "c": 5}},
	}
	check := func(want map[batchPlace]float64) {
		t.Helper()
		taken, have, err := places.draw(t.Context(), at, "p", 8)
		if err != nil || have != 5 || !maps.Equal(taken, want) {
			t.Fatalf("draw = %v, %v, %v; want %v", taken, have, err, want)
		}
	}
	check(map[batchPlace]float64{first: 3, second: 2})
	places.add(first, -2)
	places.add(newer, 4)
	check(map[batchPlace]float64{newer: 4, second: 1})
	places.add(newer, -2)
	check(map[batchPlace]float64{second: 3, newer: 2})
}

func TestBatchPlacesDrawSharesWarehouseExcessAcrossVariants(t *testing.T) {
	t.Parallel()
	at := batchPlace{"one", "v", "shop"}
	shared := batchPlace{"one", "", "source"}
	variant := batchPlace{"one", "v", "source"}
	places := &batchPlaces{
		units: map[batchPlace]float64{shared: 4, variant: 4},
		over:  map[string]map[string]float64{"p": {"shop": -8, "source": 5}},
	}
	for range 2 {
		taken, have, err := places.draw(t.Context(), at, "p", 8)
		if err != nil || have != 5 || taken[shared] != 4 || taken[variant] != 1 {
			t.Fatalf("draw = %v, %v, %v; want at most five units from source", taken, have, err)
		}
	}
}

func BenchmarkBatchPlacesDraw(b *testing.B) {
	for _, n := range []int{20, 200} {
		b.Run(fmt.Sprintf("%d-batches", n), func(b *testing.B) {
			units := make(map[batchPlace]float64, 2*n)
			targets := make([]batchPlace, n)
			for i := range targets {
				id := fmt.Sprint(i)
				targets[i] = batchPlace{id, "v", "shop"}
				units[batchPlace{id, "v", "a"}] = 4
				units[batchPlace{id, "v", "b"}] = 3
			}
			over := map[string]map[string]float64{"p": {"shop": -5, "a": 4, "b": 3}}
			b.ReportAllocs()
			for b.Loop() {
				places := batchPlaces{units: units, over: over}
				for _, target := range targets {
					if _, have, err := places.draw(b.Context(), target, "p", 7); err != nil || have != 5 {
						b.Fatalf("draw = %v, %v", have, err)
					}
				}
			}
		})
	}
}
