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

// ReplaceProtoTopRepeatedBytesField strips all existing top-level occurrences of targetField (wire type 2)
// and appends one wire-type-2 record per entry in values.
func ReplaceProtoTopRepeatedBytesField(data []byte, targetField uint64, values [][]byte) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(len(data) + len(values)*32)

	i := 0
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
			if fieldNum != targetField {
				out.Write(data[tagStart:i])
			}
		default:
			return nil, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}

	var tagBuf [binary.MaxVarintLen64]byte
	tn := binary.PutUvarint(tagBuf[:], (targetField<<3)|2)
	var lenBuf [binary.MaxVarintLen64]byte
	for _, val := range values {
		out.Write(tagBuf[:tn])
		k := binary.PutUvarint(lenBuf[:], uint64(len(val)))
		out.Write(lenBuf[:k])
		out.Write(val)
	}
	return out.Bytes(), nil
}

// UpdateDesktopTrajectoryMetadata updates repeated workspace fields (f1, f7) and project_id (f18)
// on a Desktop TrajectoryMetadata protobuf blob while preserving all other fields.
func UpdateDesktopTrajectoryMetadata(data []byte, targetURIs []string, targetProjectID string) ([]byte, error) {
	f1Vals := make([][]byte, 0, len(targetURIs))
	f7Vals := make([][]byte, 0, len(targetURIs))
	for _, u := range targetURIs {
		if u == "" {
			continue
		}
		f1Vals = append(f1Vals, EncodeSingleStringSubmessage(1, u))
		f7Vals = append(f7Vals, []byte(u))
	}

	updated, err := ReplaceProtoTopRepeatedBytesField(data, 1, f1Vals)
	if err != nil {
		return nil, err
	}
	updated, err = ReplaceProtoTopRepeatedBytesField(updated, 7, f7Vals)
	if err != nil {
		return nil, err
	}
	if targetProjectID != "" {
		updated, err = SetProtoTopStringField(updated, 18, targetProjectID)
		if err != nil {
			return nil, err
		}
	}
	return updated, nil
}

// UpdateDesktopSummaryPayload updates workspace folders (f9) and nested TrajectoryMetadata (f17)
// inside a Desktop ConversationSummary protobuf payload.
func UpdateDesktopSummaryPayload(data []byte, targetURIs []string, targetProjectID string) ([]byte, error) {
	f9Vals := make([][]byte, 0, len(targetURIs))
	for _, u := range targetURIs {
		if u == "" {
			continue
		}
		f9Vals = append(f9Vals, EncodeSingleStringSubmessage(1, u))
	}

	updated, err := ReplaceProtoTopRepeatedBytesField(data, 9, f9Vals)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	out.Grow(len(updated) + 64)
	i := 0
	for i < len(updated) {
		tagStart := i
		tag, n := binary.Uvarint(updated[i:])
		if n <= 0 {
			return nil, errInvalidProtoWire
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0:
			_, vn := binary.Uvarint(updated[i:])
			if vn <= 0 {
				return nil, errInvalidProtoWire
			}
			i += vn
			out.Write(updated[tagStart:i])
		case 1:
			if i+8 > len(updated) {
				return nil, errInvalidProtoWire
			}
			i += 8
			out.Write(updated[tagStart:i])
		case 5:
			if i+4 > len(updated) {
				return nil, errInvalidProtoWire
			}
			i += 4
			out.Write(updated[tagStart:i])
		case 2:
			ln, lnBytes := binary.Uvarint(updated[i:])
			if lnBytes <= 0 || ln > uint64(len(updated)-i-lnBytes) {
				return nil, errInvalidProtoWire
			}
			i += lnBytes
			chunk := updated[i : i+int(ln)]
			i += int(ln)

			if fieldNum == 17 {
				newMeta, err := UpdateDesktopTrajectoryMetadata(chunk, targetURIs, targetProjectID)
				if err != nil {
					return nil, err
				}
				out.Write(updated[tagStart : tagStart+n])
				var lenBuf [binary.MaxVarintLen64]byte
				k := binary.PutUvarint(lenBuf[:], uint64(len(newMeta)))
				out.Write(lenBuf[:k])
				out.Write(newMeta)
				continue
			}
			out.Write(updated[tagStart:i])
		default:
			return nil, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}
	return out.Bytes(), nil
}

// UpdateAgyhubSummaryEntries updates workspace folders and project_id for matching entries
// in agyhub_summaries_proto.pb.
func UpdateAgyhubSummaryEntries(data []byte, targetIDs map[string]bool, targetURIs []string, targetProjectID string) ([]byte, int, error) {
	if len(data) == 0 || len(targetIDs) == 0 {
		return data, 0, nil
	}

	var out bytes.Buffer
	out.Grow(len(data) + 64)
	i := 0
	updatedCount := 0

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
					if newEntry, ok, err := updateAgyhubEntryPayload(chunk, targetURIs, targetProjectID); err == nil && ok {
						out.Write(data[tagStart : tagStart+n])
						var lenBuf [binary.MaxVarintLen64]byte
						k := binary.PutUvarint(lenBuf[:], uint64(len(newEntry)))
						out.Write(lenBuf[:k])
						out.Write(newEntry)
						updatedCount++
						continue
					}
				}
			}
			out.Write(data[tagStart:i])
		default:
			return nil, 0, fmt.Errorf("%w: wire type %d", errInvalidProtoWire, wireType)
		}
	}
	if updatedCount == 0 {
		return data, 0, nil
	}
	return out.Bytes(), updatedCount, nil
}

func updateAgyhubEntryPayload(entry []byte, targetURIs []string, targetProjectID string) ([]byte, bool, error) {
	var out bytes.Buffer
	out.Grow(len(entry) + 32)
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
				newSummary, err := UpdateDesktopSummaryPayload(chunk, targetURIs, targetProjectID)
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
