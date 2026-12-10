package extract

import "bytes"

type boundedOutput struct {
	buffer    bytes.Buffer
	limit     int64
	truncated bool
}

func newBoundedOutput(limit int64) *boundedOutput {
	return &boundedOutput{limit: limit}
}

func (output *boundedOutput) Write(data []byte) (int, error) {
	remaining := output.limit - int64(output.buffer.Len())
	if remaining > 0 {
		writeLength := len(data)
		if int64(writeLength) > remaining {
			writeLength = int(remaining)
		}
		if _, err := output.buffer.Write(data[:writeLength]); err != nil {
			return 0, err
		}
	}
	if int64(len(data)) > remaining {
		output.truncated = true
	}

	return len(data), nil
}

func (output *boundedOutput) Bytes() []byte {
	return output.buffer.Bytes()
}

func (output *boundedOutput) Truncated() bool {
	return output.truncated
}
