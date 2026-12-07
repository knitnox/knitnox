package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"strings"
)

// Stand-ins for the picture and voice endpoints, so pictures in a chat and
// "Read aloud" can be tried without real models:
//
//	POST /v1/images/generations  a PNG whose colours depend on the prompt
//	POST /v1/audio/speech        a short WAV: one soft tone per word
//
// A prompt that contains the word "fail" makes each of them answer with an error.

func registerMedia() {
	http.HandleFunc("POST /v1/images/generations", mockImage)
	http.HandleFunc("POST /v1/audio/speech", mockSpeech)
}

func mediaPrompt(w http.ResponseWriter, r *http.Request, field string) (string, bool) {
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), 400)
		return "", false
	}
	prompt, _ := req[field].(string)
	if strings.Contains(strings.ToLower(prompt), "fail") {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "the mock was asked to fail"}})
		return "", false
	}
	return prompt, true
}

// mockImage paints soft diagonal bands and a sun; the prompt picks the colours.
func mockImage(w http.ResponseWriter, r *http.Request) {
	prompt, ok := mediaPrompt(w, r, "prompt")
	if !ok {
		return
	}
	h := fnv.New32a()
	h.Write([]byte(prompt))
	seed := h.Sum32()
	hue := float64(seed % 360)
	const width, height = 768, 512
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			t := float64(x+y) / float64(width+height)
			band := math.Floor(t*7) / 7
			c := hsl(hue+band*70, 0.55, 0.78-band*0.28)
			dx, dy := float64(x)-float64(width)*0.72, float64(y)-float64(height)*0.3
			if math.Hypot(dx, dy) < 70 {
				c = hsl(hue+180, 0.75, 0.86)
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(buf.Bytes())}}})
}

func hsl(h, s, l float64) color.RGBA {
	h = math.Mod(h, 360) / 360
	f := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		a := s * math.Min(l, 1-l)
		return uint8(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))))
	}
	return color.RGBA{f(0), f(8), f(4), 255}
}

// mockSpeech answers with a WAV file: one short tone per word of the text.
func mockSpeech(w http.ResponseWriter, r *http.Request) {
	text, ok := mediaPrompt(w, r, "input")
	if !ok {
		return
	}
	const rate = 16000
	words := min(max(len(strings.Fields(text)), 1), 40)
	var samples []int16
	for i := 0; i < words; i++ {
		freq := 330 + float64((i*7)%5)*55
		n := rate / 6
		for j := 0; j < n; j++ {
			fade := math.Sin(math.Pi * float64(j) / float64(n))
			samples = append(samples, int16(6000*fade*math.Sin(2*math.Pi*freq*float64(j)/rate)))
		}
		samples = append(samples, make([]int16, rate/20)...)
	}
	var buf bytes.Buffer
	size := uint32(len(samples) * 2)
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, 36+size)
	buf.WriteString("WAVEfmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(&buf, binary.LittleEndian, uint16(1)) // mono
	binary.Write(&buf, binary.LittleEndian, uint32(rate))
	binary.Write(&buf, binary.LittleEndian, uint32(rate*2))
	binary.Write(&buf, binary.LittleEndian, uint16(2))
	binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, size)
	binary.Write(&buf, binary.LittleEndian, samples)
	w.Header().Set("Content-Type", "audio/wav")
	w.Write(buf.Bytes())
}
