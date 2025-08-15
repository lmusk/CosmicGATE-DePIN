package utils

import (
	"bytes"
	"crypto/sha256"

	"github.com/goccy/go-json"
)

func PrettyJson(data interface{}) (string, error) {
	empty := ""
	tab := "\t"
	buffer := new(bytes.Buffer)
	encoder := json.NewEncoder(buffer)
	encoder.SetIndent(empty, tab)

	err := encoder.Encode(data)
	if err != nil {
		return empty, err
	}
	return buffer.String(), nil
}

func EqualDisc(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func AnchorDiscriminator(instruction string) [8]byte {
	msg := []byte("global:" + instruction)
	hash := sha256.Sum256(msg)
	var d [8]byte
	copy(d[:], hash[0:8])

	return d
}
