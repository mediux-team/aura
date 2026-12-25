package silo

import (
	"encoding/base64"
	"math"
)

// Two thumbhashes closer than this are of the same picture, as Silo can give the same picture a slightly different one.
// The same pictures measured 0.009 apart at most, and different posters at least 0.047.
const samePictureDistance = 0.02

// SamePicture is whether two image IDs from GetImageIDs are of the same picture
func (s *Silo) SamePicture(imageType, idA, idB string) bool {
	if idA == idB {
		return true
	}
	// These are hashes of the file, not thumbhashes
	if imageType == "logo" || imageType == "season_backdrop" {
		return false
	}
	return thumbhashDistance(idA, idB) < samePictureDistance
}

// thumbhash is a decoded thumbhash: a tiny version of the picture, as waves of light and color
type thumbhash struct {
	landscape bool
	average   [3]float64
	waves     [3]map[[2]int]float64
}

// decodeThumbhash reads the format from https://evanw.github.io/thumbhash
func decodeThumbhash(hash string) (decoded thumbhash, ok bool) {
	data, err := base64.StdEncoding.DecodeString(hash)
	if err != nil || len(data) < 5 {
		return decoded, false
	}
	header := int(data[0]) | int(data[1])<<8 | int(data[2])<<16
	header2 := int(data[3]) | int(data[4])<<8
	hasAlpha := header>>23 != 0
	decoded.landscape = header2>>15 != 0
	decoded.average = [3]float64{float64(header&63) / 63, float64(header>>6&63)/31.5 - 1, float64(header>>12&63)/31.5 - 1}

	long, start := 7, 5
	if hasAlpha {
		long, start = 5, 6
	}
	short := header2 & 7
	width, height := short, long
	if decoded.landscape {
		width, height = long, short
	}

	next := start * 2
	value := func() float64 {
		if next/2 >= len(data) {
			return 0
		}
		nibble := data[next/2] >> (4 * (next % 2)) & 15
		next++
		return float64(nibble)/7.5 - 1
	}
	channel := func(nx, ny int, scale float64) map[[2]int]float64 {
		waves := map[[2]int]float64{}
		for y := range ny {
			x := 0
			if y == 0 {
				x = 1
			}
			for ; x*ny < nx*(ny-y); x++ {
				waves[[2]int{x, y}] = value() * scale
			}
		}
		return waves
	}
	decoded.waves[0] = channel(max(3, width), max(3, height), float64(header>>18&31)/31)
	decoded.waves[1] = channel(3, 3, float64(header2>>3&63)/63)
	decoded.waves[2] = channel(3, 3, float64(header2>>9&63)/63)
	return decoded, true
}

// thumbhashDistance is how different two pictures look, 0 for the same thumbhash
func thumbhashDistance(hashA, hashB string) float64 {
	a, okA := decodeThumbhash(hashA)
	b, okB := decodeThumbhash(hashB)
	if !okA || !okB || a.landscape != b.landscape {
		return math.Inf(1)
	}
	total := 0.0
	for i := range a.average {
		total += math.Pow(a.average[i]-b.average[i], 2)
	}
	for i := range a.waves {
		for wave, value := range a.waves[i] {
			total += math.Pow(value-b.waves[i][wave], 2) / 2
		}
		for wave, value := range b.waves[i] {
			if _, ok := a.waves[i][wave]; !ok {
				total += value * value / 2
			}
		}
	}
	return math.Sqrt(total)
}
