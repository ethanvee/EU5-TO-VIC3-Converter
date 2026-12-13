package eu5

import (
	"bytes"
	"errors"
)

// errUnknownTokens: rakaly melted the save but did not know some binary tokens,
// usually because the game is newer than the rakaly build.
var errUnknownTokens = errors.New("rakaly did not recognise some data in this save (the game may be newer than rakaly.dll)")

// joinMeta puts the melted metadata in front of the melted gamestate, as a
// "metadata = { }" block, which is how the converter reads text saves.
func joinMeta(meta, body []byte) []byte {
	if len(meta) == 0 || bytes.Contains(body[:min(len(body), 1<<16)], []byte("metadata")) {
		return body
	}
	var out bytes.Buffer
	if bytes.Contains(meta[:min(len(meta), 256)], []byte("metadata")) {
		out.Write(meta)
	} else {
		out.WriteString("metadata={\n")
		out.Write(meta)
		out.WriteString("\n}\n")
	}
	out.WriteByte('\n')
	out.Write(body)
	return out.Bytes()
}
