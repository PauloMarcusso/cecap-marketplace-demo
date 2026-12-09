package memstore

import (
	"context"
	"io"
	"sort"
	"strings"
	"sync"
)

type fileEntry struct {
	data        []byte
	contentType string
}

// Files é um FileStore em memória para testes.
type Files struct {
	mu    sync.Mutex
	files map[string]fileEntry
}

func NewFiles() *Files { return &Files{files: map[string]fileEntry{}} }

func (f *Files) Put(_ context.Context, key string, body io.Reader, contentType string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[key] = fileEntry{data: data, contentType: contentType}
	return nil
}

const filesBase = "http://files.test/"

func (f *Files) PublicURL(key string) string { return filesBase + key }

func (f *Files) KeyOf(url string) (string, bool) {
	key, ok := strings.CutPrefix(url, filesBase)
	return key, ok && key != ""
}

func (f *Files) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, key)
	return nil
}

// Helpers de teste.

func (f *Files) Has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.files[key]
	return ok
}

func (f *Files) ContentType(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[key].contentType
}

func (f *Files) Keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]string, 0, len(f.files))
	for k := range f.files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Data devolve os bytes gravados em key (nil se não existe).
func (f *Files) Data(key string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[key].data
}
