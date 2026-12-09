package service

import (
	"bufio"
	"errors"
	"io"
	"net/http"
)

// sniff lê até 512 bytes para descobrir o tipo real do arquivo (o Content-Type
// enviado pelo cliente não é confiável) e devolve um reader que ainda contém esses bytes.
func sniff(r io.Reader) (io.Reader, string, error) {
	br := bufio.NewReaderSize(r, 512)
	head, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, "", err
	}
	return br, http.DetectContentType(head), nil
}
