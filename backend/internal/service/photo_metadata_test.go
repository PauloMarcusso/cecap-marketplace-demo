package service_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func encodeTestImage(format string, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 40), 99, 255})
		}
	}
	var b bytes.Buffer
	if format == "png" {
		_ = png.Encode(&b, img)
	} else {
		_ = jpeg.Encode(&b, img, nil)
	}
	return b.Bytes()
}

var gpsMarker = []byte("GPS-LAT-23.5505")

func exifPayload() []byte {
	return append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00"), gpsMarker...)
}

func jpegWithMetadata() []byte {
	base := encodeTestImage("jpeg", 8, 6)
	seg := func(m byte, p []byte) []byte {
		out := []byte{0xFF, m, 0, 0}
		binary.BigEndian.PutUint16(out[2:], uint16(len(p)+2))
		return append(out, p...)
	}
	// depois do SOI (e do JFIF que o encoder do Go escreve, se houver)
	extra := append(seg(0xE1, exifPayload()), seg(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), gpsMarker...))...)
	extra = append(extra, seg(0xED, append([]byte("Photoshop 3.0\x00"), gpsMarker...))...)
	extra = append(extra, seg(0xFE, gpsMarker)...)
	return append(append(append([]byte{}, base[:2]...), extra...), base[2:]...)
}

func pngChunk(typ string, data []byte) []byte {
	out := make([]byte, 4)
	binary.BigEndian.PutUint32(out, uint32(len(data)))
	out = append(out, typ...)
	out = append(out, data...)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return append(out, crc...)
}

func pngWithMetadata() []byte {
	base := encodeTestImage("png", 8, 6)
	at := 8 + 25 // depois da assinatura e do IHDR
	extra := pngChunk("eXIf", exifPayload())
	extra = append(extra, pngChunk("tEXt", append([]byte("Comment\x00"), gpsMarker...))...)
	extra = append(extra, pngChunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), gpsMarker...))...)
	extra = append(extra, pngChunk("zTXt", append([]byte("k\x00\x00"), gpsMarker...))...)
	extra = append(extra, pngChunk("tIME", make([]byte, 7))...)
	out := append(append(append([]byte{}, base[:at]...), extra...), base[at:]...)
	return append(out, gpsMarker...) // lixo depois do IEND
}

func riffChunk(id string, data []byte) []byte {
	out := []byte(id)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func riff(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	return append(out, body...)
}

// vp8lBitstream é um cabeçalho VP8L de 8x6 (assinatura 0x2F e largura/altura-1 em 14 bits).
func vp8lBitstream() []byte {
	v := uint32(8-1) | uint32(6-1)<<14
	return append([]byte{0x2F}, binary.LittleEndian.AppendUint32(nil, v)...)
}

func webpWithMetadata() []byte {
	vp8x := make([]byte, 10)
	vp8x[0] = 0x08 | 0x04 | 0x20 // EXIF, XMP e ICC
	copy(vp8x[4:], []byte{7, 0, 0, 5, 0, 0})
	return riff(
		riffChunk("VP8X", vp8x),
		riffChunk("VP8L", vp8lBitstream()),
		riffChunk("EXIF", exifPayload()),
		riffChunk("XMP ", append([]byte("<x:xmpmeta>"), gpsMarker...)),
	)
}

// webpDims lê a estrutura RIFF e devolve as dimensões e os ids dos chunks.
func webpDims(t *testing.T, b []byte) (w, h int, ids []string, vp8xFlags byte) {
	t.Helper()
	require.True(t, len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP")
	require.Equal(t, len(b)-8, int(binary.LittleEndian.Uint32(b[4:])), "tamanho do RIFF")
	for pos := 12; pos < len(b); {
		id := string(b[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(b[pos+4:]))
		d := b[pos+8 : pos+8+n]
		ids = append(ids, id)
		switch id {
		case "VP8X":
			vp8xFlags = d[0]
		case "VP8L":
			v := binary.LittleEndian.Uint32(d[1:])
			w, h = int(v&0x3FFF)+1, int(v>>14&0x3FFF)+1
		}
		pos += 8 + n + n%2
	}
	return
}

func uploadOne(t *testing.T, f *listingFixture, data []byte) ([]byte, error) {
	t.Helper()
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(data)})
	if err != nil {
		return nil, err
	}
	keys := f.files.Keys()
	require.Len(t, keys, 1)
	return f.files.Data(keys[0]), nil
}

func TestAddPhotos_JPEGGravadoSemMetadados(t *testing.T) {
	in := jpegWithMetadata()
	require.True(t, bytes.Contains(in, gpsMarker))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.False(t, bytes.Contains(got, gpsMarker))
	assert.False(t, bytes.Contains(got, []byte("Exif")))
	cfg, format, err := image.DecodeConfig(bytes.NewReader(got))
	require.NoError(t, err)
	assert.Equal(t, "jpeg", format)
	assert.Equal(t, [2]int{8, 6}, [2]int{cfg.Width, cfg.Height})
	_, err = jpeg.Decode(bytes.NewReader(got))
	assert.NoError(t, err, "continua decodificável")
}

func TestAddPhotos_PNGGravadoSemMetadados(t *testing.T) {
	in := pngWithMetadata()
	require.True(t, bytes.Contains(in, gpsMarker))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.False(t, bytes.Contains(got, gpsMarker))
	for _, typ := range []string{"eXIf", "tEXt", "iTXt", "zTXt", "tIME"} {
		assert.False(t, bytes.Contains(got, []byte(typ)), typ)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(got))
	require.NoError(t, err)
	assert.Equal(t, "png", format)
	assert.Equal(t, [2]int{8, 6}, [2]int{cfg.Width, cfg.Height})
	_, err = png.Decode(bytes.NewReader(got))
	assert.NoError(t, err)
}

func TestAddPhotos_WebPGravadoSemMetadados(t *testing.T) {
	in := webpWithMetadata()
	require.True(t, bytes.Contains(in, gpsMarker))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.False(t, bytes.Contains(got, gpsMarker))
	w, h, ids, flags := webpDims(t, got)
	assert.Equal(t, []string{"VP8X", "VP8L"}, ids)
	assert.Equal(t, [2]int{8, 6}, [2]int{w, h})
	assert.Equal(t, byte(0x20), flags, "bits de EXIF e XMP limpos, ICC intacto")
}

func TestAddPhotos_FotoDoAppPassaSemMudanca(t *testing.T) {
	// JPEG sem metadados, como o que o canvas do app gera.
	got, err := uploadOne(t, newListingFixture(t), jpegBytes)
	require.NoError(t, err)
	assert.Equal(t, jpegBytes, got)

	got, err = uploadOne(t, newListingFixture(t), pngBytes)
	require.NoError(t, err)
	assert.Equal(t, pngBytes, got)
}

func TestAddPhotos_RecusaArquivoCorrompidoOuDeOutroFormato(t *testing.T) {
	jpg := jpegWithMetadata()
	cases := map[string][]byte{
		"jpeg cortado":        jpg[:len(jpg)/2],
		"jpeg só o cabeçalho": {0xFF, 0xD8, 0xFF, 0xE0},
		"png só a assinatura": []byte("\x89PNG\r\n\x1a\n"),
		"png cortado":         pngWithMetadata()[:40],
		"webp cortado":        webpWithMetadata()[:20],
		"webp sem imagem":     riff(riffChunk("EXIF", exifPayload())),
		"riff que não é webp": append([]byte("RIFF\x04\x00\x00\x00WAVE"), make([]byte, 40)...),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			_, err := uploadOne(t, f, data)
			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "photos", verr.Field)
			assert.Empty(t, f.files.Keys())
		})
	}
}

func jpegSeg(m byte, p []byte) []byte {
	out := []byte{0xFF, m, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(p)+2))
	return append(out, p...)
}

// jpegSintetico monta SOI, extras, SOF0 e duas varreduras com RSTn e bytes 0xFF00 nos dados.
func jpegSintetico(extras ...[]byte) []byte {
	out := []byte{0xFF, 0xD8}
	for _, e := range extras {
		out = append(out, e...)
	}
	out = append(out, jpegSeg(0xC2, []byte{8, 0, 6, 0, 8, 1, 1, 0x11, 0})...)
	out = append(out, jpegSeg(0xDA, []byte{1, 1, 0, 0, 63, 0})...)
	out = append(out, 0x12, 0xFF, 0x00, 0x34, 0xFF, 0xD0, 0x56, 0xFF, 0xD1, 0x78)
	out = append(out, jpegSeg(0xDA, []byte{1, 1, 0, 0, 63, 0})...)
	out = append(out, 0x9A, 0xFF, 0x00, 0xBC)
	return append(out, 0xFF, 0xD9)
}

func TestAddPhotos_JPEGProgressivoComRSTnMantemOsDados(t *testing.T) {
	base := jpegSintetico()
	in := jpegSintetico(jpegSeg(0xE1, exifPayload()), jpegSeg(0xFE, gpsMarker))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.Equal(t, base, got, "duas varreduras e RSTn intactos, só o EXIF e o comentário saem")
}

func TestAddPhotos_JPEGMantemICCEAdobe(t *testing.T) {
	icc := jpegSeg(0xE2, append([]byte("ICC_PROFILE\x00\x01\x01"), 1, 2, 3))
	adobe := jpegSeg(0xEE, []byte("Adobe\x00\x64\x00\x00\x00\x00\x02"))
	in := jpegSintetico(jpegSeg(0xE1, exifPayload()), icc, adobe, jpegSeg(0xEE, []byte("Outro")))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.Equal(t, jpegSintetico(icc, adobe), got)
}

func TestAddPhotos_JPEGJFIFSaiSemMiniatura(t *testing.T) {
	// JFIF 1.1, sem unidade, densidade 1x1, miniatura 2x2 RGB (12 bytes) com marca reconhecível.
	thumb := append([]byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x02\x02"), []byte("THUMBNAIL-PIX")[:12]...)
	in := jpegSintetico(jpegSeg(0xE0, thumb))
	limpo := jpegSeg(0xE0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.Equal(t, jpegSintetico(limpo), got)
	assert.Len(t, limpo, 2+16)
	assert.NotContains(t, string(got), "THUMBNAIL")

	// com um JPEG real: continua decodificando com as mesmas dimensões
	base := encodeTestImage("jpeg", 8, 6)
	real := append(append(append([]byte{}, base[:2]...), jpegSeg(0xE0, thumb)...), base[2:]...)
	got, err = uploadOne(t, newListingFixture(t), real)
	require.NoError(t, err)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(got))
	require.NoError(t, err)
	assert.Equal(t, 8, cfg.Width)
	assert.Equal(t, 6, cfg.Height)
	assert.NotContains(t, string(got), "THUMBNAIL")
}

func TestAddPhotos_RecusaJFIFCurto(t *testing.T) {
	f := newListingFixture(t)
	_, err := uploadOne(t, f, jpegSintetico(jpegSeg(0xE0, []byte("JFIF\x00\x01\x01"))))
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "photos", verr.Field)
}

func TestAddPhotos_RecusaEntradaHostil(t *testing.T) {
	pngBase := encodeTestImage("png", 8, 6)
	hugePNG := append(append([]byte{}, pngBase[:8]...), 0xFF, 0xFF, 0xFF, 0xFF, 'I', 'H', 'D', 'R')
	hugeWebP := append([]byte("RIFF\x10\x00\x00\x00WEBPVP8L"), 0xFF, 0xFF, 0xFF, 0xFF, 0, 0, 0, 0)
	anmfHuge := append([]byte("VP8L\xFF\xFF\xFF\xFF"), 0, 0)
	cases := map[string][]byte{
		"jpeg segmento com tamanho 0":     jpegSintetico([]byte{0xFF, 0xE1, 0x00, 0x00}),
		"jpeg segmento com tamanho 1":     jpegSintetico([]byte{0xFF, 0xE1, 0x00, 0x01}),
		"jpeg segmento maior que arquivo": jpegSintetico([]byte{0xFF, 0xE1, 0xFF, 0xFF, 1, 2}),
		"png chunk maior que arquivo":     hugePNG,
		"png sem IDAT":                    append(append([]byte{}, pngBase[:33]...), pngChunk("IEND", nil)...),
		"webp chunk maior que arquivo":    hugeWebP,
		"webp anmf vazio":                 riff(riffChunk("VP8X", make([]byte, 10)), riffChunk("ANMF", nil)),
		"webp anmf sem imagem":            riff(riffChunk("VP8X", make([]byte, 10)), riffChunk("ANMF", append(make([]byte, 16), riffChunk("EXIF", exifPayload())...))),
		"webp anmf com sub-chunk gigante": riff(riffChunk("VP8X", make([]byte, 10)), riffChunk("ANMF", append(make([]byte, 16), anmfHuge...))),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			_, err := uploadOne(t, f, data)
			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "photos", verr.Field)
			assert.Empty(t, f.files.Keys())
		})
	}
}

func TestAddPhotos_PNGMantemAPNGEPerfilDeCor(t *testing.T) {
	base := encodeTestImage("png", 8, 6)
	at := 8 + 25
	keep := pngChunk("acTL", make([]byte, 8))
	keep = append(keep, pngChunk("iCCP", append([]byte("icc\x00\x00"), 9, 9))...)
	keep = append(keep, pngChunk("cICP", []byte{1, 13, 0, 1})...)
	keep = append(keep, pngChunk("bKGD", []byte{0, 1, 0, 2, 0, 3})...)
	keep = append(keep, pngChunk("fcTL", make([]byte, 26))...)
	in := append(append(append([]byte{}, base[:at]...), keep...), base[at:]...)
	in = append(in[:len(in)-12], append(pngChunk("fdAT", make([]byte, 8)), in[len(in)-12:]...)...)
	in = append(in[:at], append(pngChunk("eXIf", exifPayload()), in[at:]...)...)

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	for _, typ := range []string{"acTL", "iCCP", "cICP", "bKGD", "fcTL", "fdAT"} {
		assert.True(t, bytes.Contains(got, []byte(typ)), typ)
	}
	assert.False(t, bytes.Contains(got, []byte("eXIf")))
	assert.False(t, bytes.Contains(got, gpsMarker))
}

func TestAddPhotos_WebPAnimadoLimpaMetadadosDentroDoANMF(t *testing.T) {
	frameHdr := make([]byte, 16)
	alph := riffChunk("ALPH", []byte{1, 2, 3})
	vp8l := riffChunk("VP8L", vp8lBitstream())
	frame := func(subs ...[]byte) []byte {
		p := append([]byte{}, frameHdr...)
		for _, s := range subs {
			p = append(p, s...)
		}
		return riffChunk("ANMF", p)
	}
	vp8x := make([]byte, 10)
	vp8x[0] = 0x02 | 0x10 // animação e alfa
	in := riff(riffChunk("VP8X", vp8x), riffChunk("ANIM", make([]byte, 6)),
		frame(riffChunk("EXIF", exifPayload()), alph, vp8l, riffChunk("XMP ", gpsMarker)))
	want := riff(riffChunk("VP8X", vp8x), riffChunk("ANIM", make([]byte, 6)), frame(alph, vp8l))

	got, err := uploadOne(t, newListingFixture(t), in)

	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.False(t, bytes.Contains(got, gpsMarker))
}
