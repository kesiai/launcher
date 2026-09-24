package utils

import "io"

// ProgressWriter 实现 io.Writer 接口，用于统计写入字节数并按节流回调进度。
type ProgressWriter struct {
	total    int64
	written  int64
	lastSent float64
	// onProgress 进度回调（0-1）。构造时可选；为 nil 时只计数不回调。
	onProgress func(ratio float64)
}

func NewProgressWriter(total int64, onProgress func(ratio float64)) *ProgressWriter {
	return &ProgressWriter{
		total:      total,
		onProgress: onProgress,
	}
}

func (pw *ProgressWriter) Write(p []byte) (int, error) {
	n := len(p)
	pw.written += int64(n)

	if pw.onProgress != nil && pw.total > 0 {
		ratio := float64(pw.written) / float64(pw.total)
		// 节流：进度每增加 1% 才回调一次，避免高频事件打满 IPC
		if ratio-pw.lastSent >= 0.01 || ratio >= 1 {
			pw.lastSent = ratio
			pw.onProgress(ratio)
		}
	}

	return n, nil
}

// ProgressReader 实现 io.Reader 接口，用于统计读取字节数并按节流回调进度。
type ProgressReader struct {
	io.Reader
	total    int64
	readed   int64
	lastSent float64
	// onProgress 进度回调（0-1）。构造时可选；为 nil 时只计数不回调。
	onProgress func(ratio float64)
}

func NewProgressReader(reader io.Reader, total int64, onProgress func(ratio float64)) *ProgressReader {
	return &ProgressReader{
		Reader:     reader,
		total:      total,
		onProgress: onProgress,
	}
}

func (pr *ProgressReader) Read(p []byte) (int, error) {
	n, err := pr.Reader.Read(p)
	if err != nil {
		return n, err
	}

	pr.readed += int64(n)
	if pr.onProgress != nil && pr.total > 0 {
		ratio := float64(pr.readed) / float64(pr.total)
		// 节流：进度每增加 1% 才回调一次，避免高频事件打满 IPC
		if ratio-pr.lastSent >= 0.01 || ratio >= 1 {
			pr.lastSent = ratio
			pr.onProgress(ratio)
		}
	}

	return n, nil
}
