package geminiweb

import (
	"bytes"
	"strconv"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

const maxStreamRecordBytes = 8 << 20

// StreamDecoder incrementally consumes raw Gemini Web response bytes. It
// frames records before JSON parsing so an upstream record split over any
// number of reads cannot turn into invented model output.
type StreamDecoder struct {
	framer       streamRecordFramer
	state        *StreamState
	sawWRBFR     bool
	sawCandidate bool
	closed       bool
}

func NewStreamDecoder() *StreamDecoder {
	return NewStreamDecoderWithState(NewStreamState())
}

// NewStreamDecoderWithState creates a fresh byte framer while retaining the
// supplied cumulative state. The concrete provider uses that only for a
// same-account retry; it never merges output from a different provider.
func NewStreamDecoderWithState(state *StreamState) *StreamDecoder {
	if state == nil {
		state = NewStreamState()
	}
	return &StreamDecoder{state: state}
}

// Push consumes newly received upstream bytes and returns only deltas proven
// by complete reviewed records. It must be called in the order bytes arrive.
func (d *StreamDecoder) Push(chunk []byte) ([]StreamUpdate, error) {
	if d == nil || d.closed {
		return nil, streamDecodeError(domain.ErrorStreamDecodeFailed, "stream decoder is closed")
	}
	records, err := d.framer.Feed(chunk, false)
	if err != nil {
		return nil, err
	}
	return d.consumeRecords(records)
}

// Close finishes framing at EOF. A partial length-framed record or a stream
// containing no reviewed candidate is treated as an upstream protocol change,
// not as a successful empty response.
func (d *StreamDecoder) Close() ([]StreamUpdate, error) {
	if d == nil || d.closed {
		return nil, streamDecodeError(domain.ErrorStreamDecodeFailed, "stream decoder is closed")
	}
	d.closed = true
	records, err := d.framer.Feed(nil, true)
	if err != nil {
		return nil, err
	}
	updates, err := d.consumeRecords(records)
	if err != nil {
		return nil, err
	}
	if !d.sawWRBFR || !d.sawCandidate {
		return nil, streamDecodeError(domain.ErrorUpstreamProtocolChanged, "stream ended without a reviewed response candidate")
	}
	return updates, nil
}

func (d *StreamDecoder) State() DecodedGenerateResponse {
	if d == nil || d.state == nil {
		return DecodedGenerateResponse{}
	}
	return d.state.Snapshot()
}

func (d *StreamDecoder) HasEmittedOutput() bool {
	return d != nil && d.state != nil && d.state.HasEmittedOutput()
}

func (d *StreamDecoder) consumeRecords(rawRecords [][]byte) ([]StreamUpdate, error) {
	updates := make([]StreamUpdate, 0)
	for _, rawRecord := range rawRecords {
		records, err := decodeResponseRecordLine(bytes.TrimSpace(rawRecord))
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			if containsBardErrorInfo(record) {
				return nil, streamDecodeError(domain.ErrorUpstreamForbidden, "Gemini Web returned BardErrorInfo")
			}
			if !isWRBFRRecord(record) {
				continue
			}
			d.sawWRBFR = true
			decoded, hasCandidate, err := decodeWRBFRRecord(record)
			if err != nil {
				return nil, err
			}
			if !hasCandidate {
				continue
			}
			d.sawCandidate = true
			update, err := d.state.Apply(decoded)
			if err != nil {
				return nil, err
			}
			updates = append(updates, update)
		}
	}
	return updates, nil
}

// streamRecordFramer accepts both observed newline-delimited records and the
// Gemini Web numeric-length form. Length-prefixed records are cut by bytes,
// not runes or delimiter guesses, so embedded JSON whitespace cannot corrupt
// a split record.
type streamRecordFramer struct {
	buffer         []byte
	expectedLength int
}

func (f *streamRecordFramer) Feed(chunk []byte, finished bool) ([][]byte, error) {
	if len(chunk) > 0 {
		if len(f.buffer)+len(chunk) > maxStreamRecordBytes {
			return nil, streamDecodeError(domain.ErrorUpstreamProtocolChanged, "stream record exceeds configured safety limit")
		}
		f.buffer = append(f.buffer, chunk...)
	}

	records := make([][]byte, 0)
	for {
		if f.expectedLength > 0 {
			if len(f.buffer) < f.expectedLength {
				if finished {
					return nil, streamDecodeError(domain.ErrorUpstreamProtocolChanged, "length-framed stream record is truncated")
				}
				break
			}
			records = append(records, append([]byte(nil), f.buffer[:f.expectedLength]...))
			f.buffer = f.buffer[f.expectedLength:]
			f.expectedLength = 0
			f.discardRecordTerminator()
			continue
		}

		newline := bytes.IndexByte(f.buffer, '\n')
		if newline < 0 {
			if !finished {
				break
			}
			line := bytes.TrimSpace(f.buffer)
			f.buffer = nil
			if len(line) == 0 {
				break
			}
			if err := f.consumeLine(line, &records); err != nil {
				return nil, err
			}
			if f.expectedLength > 0 {
				return nil, streamDecodeError(domain.ErrorUpstreamProtocolChanged, "length-framed stream record is missing its payload")
			}
			break
		}

		line := bytes.TrimSpace(f.buffer[:newline])
		f.buffer = f.buffer[newline+1:]
		if len(line) == 0 {
			continue
		}
		if err := f.consumeLine(line, &records); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func (f *streamRecordFramer) consumeLine(line []byte, records *[][]byte) error {
	line = bytes.TrimSpace(line)
	if bytes.HasPrefix(line, []byte(protocol.AntiXSSIPrefixV1)) {
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte(protocol.AntiXSSIPrefixV1)))
	}
	if len(line) == 0 {
		return nil
	}
	if isRecordLengthLine(line) {
		length, err := strconv.Atoi(string(line))
		if err != nil || length <= 0 || length > maxStreamRecordBytes {
			return streamDecodeError(domain.ErrorUpstreamProtocolChanged, "stream record length is invalid")
		}
		if f.expectedLength != 0 {
			return streamDecodeError(domain.ErrorUpstreamProtocolChanged, "stream record length overlaps a pending record")
		}
		f.expectedLength = length
		return nil
	}
	if len(line) > maxStreamRecordBytes {
		return streamDecodeError(domain.ErrorUpstreamProtocolChanged, "stream record exceeds configured safety limit")
	}
	*records = append(*records, append([]byte(nil), line...))
	return nil
}

func (f *streamRecordFramer) discardRecordTerminator() {
	if len(f.buffer) == 0 {
		return
	}
	if f.buffer[0] == '\r' {
		f.buffer = f.buffer[1:]
	}
	if len(f.buffer) > 0 && f.buffer[0] == '\n' {
		f.buffer = f.buffer[1:]
	}
}
