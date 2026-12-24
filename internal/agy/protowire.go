package agy

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

var errInvalidProtoWire = errors.New("invalid protobuf wire format")

// RewriteProtoStrings parses a Protobuf wire-format byte stream without a schema,
// recursively rewriting any length-delimited string/bytes field where replace(s) returns true,
// and recomputing all enclosing varint length prefixes. Unknown or non-protobuf raw binary
// sub-blobs are preserved byte-for-byte.
func RewriteProtoStrings(data []byte, replace func(string) (string, bool)) ([]byte, int, error) {
	if len(data) == 0 {
		return data, 0, nil
	}

	var out bytes.Buffer
	out.Grow(len(data) + 32)

	i := 0
	totalReplaced := 0

	for i < len(data) {
		tagStart := i
		tag, n := binary.Uvarint(data[i:])
		if n <= 0 {
			return nil, 0, errInvalidProtoWire
		}
		i += n
		wireType := tag & 0x7

		switch wireType {
		case 0: // varint
			_, vn := binary.Uvarint(data[i:])
			if vn <= 0 {
				return nil, 0, errInvalidProtoWire
			}
			i += vn
			out.Write(data[tagStart:i])

		case 1: // 64-bit
			if i+8 > len(data) {
				return nil, 0, errInvalidProtoWire
			}
			i += 8
			out.Write(data[tagStart:i])

		case 5: // 32-bit
			if i+4 > len(data) {
				return nil, 0, errInvalidProtoWire
			}
			i += 4
			out.Write(data[tagStart:i])

		case 2: // length-delimited
			ln, lnBytes := binary.Uvarint(data[i:])
			if lnBytes <= 0 || ln > uint64(len(data)-i-lnBytes) {
				return nil, 0, errInvalidProtoWire
			}
			i += lnBytes
			chunk := data[i : i+int(ln)]
			i += int(ln)

			newChunk := chunk
			replacedHere := false

			if repl, ok := replace(string(chunk)); ok {
				newChunk = []byte(repl)
				totalReplaced++
				replacedHere = true
			} else if sub, subCount, err := RewriteProtoStrings(chunk, replace); err == nil && subCount > 0 {
				newChunk = sub
				totalReplaced += subCount
				replacedHere = true
			}

			out.Write(data[tagStart : tagStart+n])
			if replacedHere {
				var lenBuf [binary.MaxVarintLen64]byte
				k := binary.PutUvarint(lenBuf[:], uint64(len(newChunk)))
				out.Write(lenBuf[:k])
				out.Write(newChunk)
			} else {
				out.Write(data[tagStart+n : i])
			}

		default:
			return nil, 0, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	if totalReplaced == 0 {
		return data, 0, nil
	}
	return out.Bytes(), totalReplaced, nil
}

// RewriteJetboxSummaryEntries rewrites only entries in jetbox_summaries_proto.pb
// whose conversation ID (field 1 string inside top-level field 1) is in targetIDs.
// All other entries are preserved byte-for-byte.
func RewriteJetboxSummaryEntries(data []byte, targetIDs map[string]bool, replace func(string) (string, bool)) ([]byte, int, error) {
	if len(data) == 0 || len(targetIDs) == 0 {
		return data, 0, nil
	}

	var out bytes.Buffer
	out.Grow(len(data) + 32)

	i := 0
	totalReplaced := 0

	for i < len(data) {
		tagStart := i
		tag, n := binary.Uvarint(data[i:])
		if n <= 0 {
			return nil, 0, errInvalidProtoWire
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0:
			_, vn := binary.Uvarint(data[i:])
			if vn <= 0 {
				return nil, 0, errInvalidProtoWire
			}
			i += vn
			out.Write(data[tagStart:i])
		case 1:
			if i+8 > len(data) {
				return nil, 0, errInvalidProtoWire
			}
			i += 8
			out.Write(data[tagStart:i])
		case 5:
			if i+4 > len(data) {
				return nil, 0, errInvalidProtoWire
			}
			i += 4
			out.Write(data[tagStart:i])
		case 2:
			ln, lnBytes := binary.Uvarint(data[i:])
			if lnBytes <= 0 || ln > uint64(len(data)-i-lnBytes) {
				return nil, 0, errInvalidProtoWire
			}
			i += lnBytes
			chunk := data[i : i+int(ln)]
			i += int(ln)

			if fieldNum == 1 {
				if cid := extractFirstStringField(chunk); cid != "" && targetIDs[cid] {
					if rewritten, count, err := RewriteProtoStrings(chunk, replace); err == nil && count > 0 {
						out.Write(data[tagStart : tagStart+n])
						var lenBuf [binary.MaxVarintLen64]byte
						k := binary.PutUvarint(lenBuf[:], uint64(len(rewritten)))
						out.Write(lenBuf[:k])
						out.Write(rewritten)
						totalReplaced += count
						continue
					}
				}
			}
			out.Write(data[tagStart:i])
		default:
			return nil, 0, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	if totalReplaced == 0 {
		return data, 0, nil
	}
	return out.Bytes(), totalReplaced, nil
}

func extractFirstStringField(entry []byte) string {
	if len(entry) == 0 {
		return ""
	}
	tag, n := binary.Uvarint(entry)
	if n <= 0 || (tag>>3) != 1 || (tag&0x7) != 2 {
		return ""
	}
	ln, lnBytes := binary.Uvarint(entry[n:])
	if lnBytes <= 0 || ln > uint64(len(entry)-n-lnBytes) {
		return ""
	}
	return string(entry[n+lnBytes : n+lnBytes+int(ln)])
}

// EncodeSingleStringSubmessage encodes a protobuf submessage containing a single wire-type-2 string field.
func EncodeSingleStringSubmessage(fieldNum uint64, val string) []byte {
	var buf bytes.Buffer
	var tagBuf [binary.MaxVarintLen64]byte
	tn := binary.PutUvarint(tagBuf[:], (fieldNum<<3)|2)
	buf.Write(tagBuf[:tn])
	var lenBuf [binary.MaxVarintLen64]byte
	ln := binary.PutUvarint(lenBuf[:], uint64(len(val)))
	buf.Write(lenBuf[:ln])
	buf.WriteString(val)
	return buf.Bytes()
}

// SetProtoTopStringField replaces (or appends if absent) a top-level wire-type-2 string field.
func SetProtoTopStringField(data []byte, targetField uint64, newValue string) ([]byte, error) {
	return SetProtoTopBytesField(data, targetField, []byte(newValue))
}

// SetProtoTopBytesField replaces (or appends if absent) a top-level wire-type-2 length-delimited field.
func SetProtoTopBytesField(data []byte, targetField uint64, newValue []byte) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(len(data) + len(newValue) + 8)

	i := 0
	replaced := false

	for i < len(data) {
		tagStart := i
		tag, n := binary.Uvarint(data[i:])
		if n <= 0 {
			return nil, errInvalidProtoWire
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0:
			_, vn := binary.Uvarint(data[i:])
			if vn <= 0 {
				return nil, errInvalidProtoWire
			}
			i += vn
			out.Write(data[tagStart:i])
		case 1:
			if i+8 > len(data) {
				return nil, errInvalidProtoWire
			}
			i += 8
			out.Write(data[tagStart:i])
		case 5:
			if i+4 > len(data) {
				return nil, errInvalidProtoWire
			}
			i += 4
			out.Write(data[tagStart:i])
		case 2:
			ln, lnBytes := binary.Uvarint(data[i:])
			if lnBytes <= 0 || ln > uint64(len(data)-i-lnBytes) {
				return nil, errInvalidProtoWire
			}
			i += lnBytes + int(ln)

			if fieldNum == targetField {
				if !replaced {
					out.Write(data[tagStart : tagStart+n])
					var lenBuf [binary.MaxVarintLen64]byte
					k := binary.PutUvarint(lenBuf[:], uint64(len(newValue)))
					out.Write(lenBuf[:k])
					out.Write(newValue)
					replaced = true
				}
			} else {
				out.Write(data[tagStart:i])
			}
		default:
			return nil, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	if !replaced {
		var tagBuf [binary.MaxVarintLen64]byte
		tn := binary.PutUvarint(tagBuf[:], (targetField<<3)|2)
		out.Write(tagBuf[:tn])
		var lenBuf [binary.MaxVarintLen64]byte
		k := binary.PutUvarint(lenBuf[:], uint64(len(newValue)))
		out.Write(lenBuf[:k])
		out.Write(newValue)
	}
	return out.Bytes(), nil
}

// UpdateJetboxSummaryTitle updates field 1 (title) inside the summary payload (field 2)
// of the entry matching targetID in jetbox_summaries_proto.pb.
func UpdateJetboxSummaryTitle(data []byte, targetID, newTitle string) ([]byte, bool, error) {
	if len(data) == 0 || targetID == "" {
		return data, false, nil
	}

	var out bytes.Buffer
	out.Grow(len(data) + len(newTitle) + 16)

	i := 0
	updated := false

	for i < len(data) {
		tagStart := i
		tag, n := binary.Uvarint(data[i:])
		if n <= 0 {
			return nil, false, errInvalidProtoWire
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0:
			_, vn := binary.Uvarint(data[i:])
			if vn <= 0 {
				return nil, false, errInvalidProtoWire
			}
			i += vn
			out.Write(data[tagStart:i])
		case 1:
			if i+8 > len(data) {
				return nil, false, errInvalidProtoWire
			}
			i += 8
			out.Write(data[tagStart:i])
		case 5:
			if i+4 > len(data) {
				return nil, false, errInvalidProtoWire
			}
			i += 4
			out.Write(data[tagStart:i])
		case 2:
			ln, lnBytes := binary.Uvarint(data[i:])
			if lnBytes <= 0 || ln > uint64(len(data)-i-lnBytes) {
				return nil, false, errInvalidProtoWire
			}
			i += lnBytes
			chunk := data[i : i+int(ln)]
			i += int(ln)

			if fieldNum == 1 && extractFirstStringField(chunk) == targetID {
				if newEntry, ok, err := updateJetboxEntryTitle(chunk, newTitle); err == nil && ok {
					out.Write(data[tagStart : tagStart+n])
					var lenBuf [binary.MaxVarintLen64]byte
					k := binary.PutUvarint(lenBuf[:], uint64(len(newEntry)))
					out.Write(lenBuf[:k])
					out.Write(newEntry)
					updated = true
					continue
				}
			}
			out.Write(data[tagStart:i])
		default:
			return nil, false, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	if !updated {
		return data, false, nil
	}
	return out.Bytes(), true, nil
}

func updateJetboxEntryTitle(entry []byte, newTitle string) ([]byte, bool, error) {
	var out bytes.Buffer
	out.Grow(len(entry) + len(newTitle) + 8)

	i := 0
	updated := false

	for i < len(entry) {
		tagStart := i
		tag, n := binary.Uvarint(entry[i:])
		if n <= 0 {
			return nil, false, errInvalidProtoWire
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0:
			_, vn := binary.Uvarint(entry[i:])
			if vn <= 0 {
				return nil, false, errInvalidProtoWire
			}
			i += vn
			out.Write(entry[tagStart:i])
		case 1:
			if i+8 > len(entry) {
				return nil, false, errInvalidProtoWire
			}
			i += 8
			out.Write(entry[tagStart:i])
		case 5:
			if i+4 > len(entry) {
				return nil, false, errInvalidProtoWire
			}
			i += 4
			out.Write(entry[tagStart:i])
		case 2:
			ln, lnBytes := binary.Uvarint(entry[i:])
			if lnBytes <= 0 || ln > uint64(len(entry)-i-lnBytes) {
				return nil, false, errInvalidProtoWire
			}
			i += lnBytes
			chunk := entry[i : i+int(ln)]
			i += int(ln)

			if fieldNum == 2 {
				newSummary, err := SetProtoTopStringField(chunk, 1, newTitle)
				if err != nil {
					return nil, false, err
				}
				out.Write(entry[tagStart : tagStart+n])
				var lenBuf [binary.MaxVarintLen64]byte
				k := binary.PutUvarint(lenBuf[:], uint64(len(newSummary)))
				out.Write(lenBuf[:k])
				out.Write(newSummary)
				updated = true
				continue
			}
			out.Write(entry[tagStart:i])
		default:
			return nil, false, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	return out.Bytes(), updated, nil
}
