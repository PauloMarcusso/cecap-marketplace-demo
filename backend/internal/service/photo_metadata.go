package service

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// errPhotoMalformed marca arquivo que não é do formato que aparenta ser ou está corrompido.
var errPhotoMalformed = errors.New("foto malformada")

// stripPhotoMetadata devolve a foto sem EXIF, XMP, IPTC, GPS, comentários nem miniaturas,
// removendo os blocos no nível do contêiner, sem decodificar a imagem (os pixels não mudam).
// ct é o tipo detectado pelo conteúdo (image/jpeg, image/png ou image/webp). Perde-se a
// rotação do EXIF, de propósito. O perfil de cor (ICC) fica, pois muda a aparência.
func stripPhotoMetadata(ct string, data []byte) ([]byte, error) {
	switch ct {
	case "image/jpeg":
		return stripJPEG(data)
	case "image/png":
		return stripPNG(data)
	case "image/webp":
		return stripWebP(data)
	}
	return nil, errPhotoMalformed
}

func stripJPEG(data []byte) ([]byte, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errPhotoMalformed
	}
	out := []byte{0xFF, 0xD8}
	pos := 2
	sawFrame, sawScan := false, false
	for pos < len(data) {
		if data[pos] != 0xFF {
			return nil, errPhotoMalformed
		}
		for pos < len(data) && data[pos] == 0xFF { // bytes de preenchimento
			pos++
		}
		if pos >= len(data) {
			return nil, errPhotoMalformed
		}
		m := data[pos]
		pos++
		if m == 0xD9 { // EOI
			if !sawFrame || !sawScan {
				return nil, errPhotoMalformed
			}
			return append(out, 0xFF, 0xD9), nil
		}
		if m == 0x00 || m == 0x01 || (m >= 0xD0 && m <= 0xD8) {
			return nil, errPhotoMalformed
		}
		if pos+2 > len(data) {
			return nil, errPhotoMalformed
		}
		n := int(binary.BigEndian.Uint16(data[pos:]))
		if n < 2 || pos+n > len(data) {
			return nil, errPhotoMalformed
		}
		seg := data[pos : pos+n]
		pos += n
		switch {
		case m == 0xC0 || m == 0xC1 || m == 0xC2 || m == 0xC3 || (m >= 0xC5 && m <= 0xC7) || (m >= 0xC9 && m <= 0xCB) || (m >= 0xCD && m <= 0xCF):
			sawFrame = true
		case m == 0xDA:
			if !sawFrame {
				return nil, errPhotoMalformed
			}
			sawScan = true
		}
		keep := !(m >= 0xE0 && m <= 0xEF) && m != 0xFE // descarta APPn e COM
		if m == 0xE0 {                                 // JFIF
			keep = bytes.HasPrefix(seg[2:], []byte("JFIF\x00"))
			if keep {
				// só o cabeçalho de 14 bytes (id, versão, unidades, densidades); a miniatura
				// RGB embutida pode ser prévia da imagem original, então sai (0x0).
				if len(seg) < 16 {
					return nil, errPhotoMalformed
				}
				clean := append([]byte{}, seg[:16]...)
				binary.BigEndian.PutUint16(clean, 16)
				clean[14], clean[15] = 0, 0
				seg = clean
			}
		}
		if m == 0xEE { // APP14 "Adobe": flag de transformação de cor (YCCK/CMYK), muda a aparência
			keep = bytes.HasPrefix(seg[2:], []byte("Adobe"))
		}
		if m == 0xE2 { // só o perfil ICC
			keep = bytes.HasPrefix(seg[2:], []byte("ICC_PROFILE\x00"))
		}
		if keep {
			out = append(out, 0xFF, m)
			out = append(out, seg...)
		}
		if m == 0xDA { // dados da varredura, até o próximo marcador de verdade
			start := pos
			for pos+1 < len(data) {
				if data[pos] == 0xFF && data[pos+1] != 0x00 && !(data[pos+1] >= 0xD0 && data[pos+1] <= 0xD7) && data[pos+1] != 0xFF {
					break
				}
				pos++
			}
			if pos+1 >= len(data) {
				return nil, errPhotoMalformed
			}
			out = append(out, data[start:pos]...)
		}
	}
	return nil, errPhotoMalformed
}

var pngKeep = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true,
	"cHRM": true, "sRGB": true, "iCCP": true, "sBIT": true, "pHYs": true,
	// aparência (HDR, cor e fundo), sem dado pessoal
	"cICP": true, "bKGD": true, "mDCv": true, "cLLi": true,
	// animação (APNG)
	"acTL": true, "fcTL": true, "fdAT": true,
}

func stripPNG(data []byte) ([]byte, error) {
	sig := []byte("\x89PNG\r\n\x1a\n")
	if !bytes.HasPrefix(data, sig) {
		return nil, errPhotoMalformed
	}
	out := append([]byte{}, sig...)
	pos := len(sig)
	first, sawIDAT := true, false
	for pos+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos:]))
		typ := string(data[pos+4 : pos+8])
		end := pos + 12 + n
		if n < 0 || n > len(data) || end > len(data) {
			return nil, errPhotoMalformed
		}
		if first && typ != "IHDR" {
			return nil, errPhotoMalformed
		}
		first = false
		if typ == "IDAT" {
			sawIDAT = true
		}
		if typ == "IEND" && !sawIDAT {
			return nil, errPhotoMalformed
		}
		if pngKeep[typ] {
			out = append(out, data[pos:end]...)
		}
		pos = end
		if typ == "IEND" {
			return out, nil // o que vier depois do IEND é descartado
		}
	}
	return nil, errPhotoMalformed
}

func stripWebP(data []byte) ([]byte, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errPhotoMalformed
	}
	total := int(binary.LittleEndian.Uint32(data[4:])) + 8
	if total < 12 || total > len(data) {
		return nil, errPhotoMalformed
	}
	data = data[:total]
	body := []byte("WEBP")
	pos := 12
	sawImage := false
	for pos < len(data) {
		if pos+8 > len(data) {
			return nil, errPhotoMalformed
		}
		id := string(data[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(data[pos+4:]))
		if n < 0 || pos+8+n > len(data) {
			return nil, errPhotoMalformed
		}
		payload := data[pos+8 : pos+8+n]
		chunk := append([]byte{}, data[pos:pos+8+n]...)
		pos += 8 + n
		if n%2 == 1 {
			if pos < len(data) {
				pos++
			}
			chunk = append(chunk, 0)
		}
		switch id {
		case "EXIF", "XMP ":
			continue
		case "VP8 ", "VP8L":
			sawImage = true
		case "ANMF":
			frame, ok := stripANMF(payload)
			if !ok {
				return nil, errPhotoMalformed
			}
			sawImage = true
			chunk = riffChunk("ANMF", frame)
		case "VP8X":
			if n < 10 {
				return nil, errPhotoMalformed
			}
			chunk[8] &^= 0x08 | 0x04 // bits de EXIF e XMP
		case "ALPH", "ANIM", "ICCP":
		default:
			continue // chunk desconhecido
		}
		body = append(body, chunk...)
	}
	if !sawImage {
		return nil, errPhotoMalformed
	}
	out := make([]byte, 8, 8+len(body))
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(len(body)))
	return append(out, body...), nil
}

func riffChunk(id string, payload []byte) []byte {
	out := append([]byte(id), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(payload)))
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

// stripANMF mantém do quadro de animação o cabeçalho de 16 bytes e só os sub-chunks
// ALPH, VP8 e VP8L; exige imagem (VP8 ou VP8L) e devolve false se a estrutura não fechar.
func stripANMF(p []byte) ([]byte, bool) {
	if len(p) < 16 {
		return nil, false
	}
	out := append([]byte{}, p[:16]...)
	pos := 16
	sawImage := false
	for pos < len(p) {
		if pos+8 > len(p) {
			return nil, false
		}
		id := string(p[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(p[pos+4:]))
		if n < 0 || n > len(p) || pos+8+n > len(p) {
			return nil, false
		}
		data := p[pos+8 : pos+8+n]
		pos += 8 + n
		if n%2 == 1 && pos < len(p) {
			pos++
		}
		switch id {
		case "VP8 ", "VP8L":
			sawImage = true
			out = append(out, riffChunk(id, data)...)
		case "ALPH":
			out = append(out, riffChunk(id, data)...)
		}
	}
	return out, sawImage
}
