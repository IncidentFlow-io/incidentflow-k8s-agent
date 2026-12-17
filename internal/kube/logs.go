package kube

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
)

func (s *Service) GetPodLogs(ctx context.Context, namespace, pod, container string, tailLines int64, sinceMinutes *int64, maxBytes int64) (LogResult, error) {
	opts := &corev1.PodLogOptions{TailLines: &tailLines}
	opts.Container = container
	if sinceMinutes != nil {
		sinceSeconds := *sinceMinutes * 60
		opts.SinceSeconds = &sinceSeconds
		opts.Timestamps = true
	}
	req := s.client.CoreV1().Pods(namespace).GetLogs(pod, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		return LogResult{}, err
	}
	defer stream.Close()

	coverage := LogCoverage{SinceMinutes: sinceMinutes, Container: container, TailLines: tailLines}
	var buf bytes.Buffer
	limit := maxBytes + 1
	if opts.Timestamps {
		err = readTimestampedLogs(&buf, stream, limit, &coverage)
	} else {
		_, err = io.CopyN(&buf, stream, limit)
	}
	if err != nil && err != io.EOF {
		return LogResult{}, fmt.Errorf("read pod logs: %w", err)
	}
	logs := buf.String()
	truncated := int64(len(logs)) > maxBytes
	if truncated {
		logs = logs[:maxBytes]
	}
	lines := int64(strings.Count(logs, "\n"))
	if logs != "" && !strings.HasSuffix(logs, "\n") {
		lines++
	}
	coverage.ReturnedLines = lines
	coverage.LineLimitReached = lines >= tailLines
	coverage.ByteTruncated = truncated
	coverage.Status = "available_logs"
	if truncated || coverage.LineLimitReached {
		coverage.Status = "bounded"
	}
	return LogResult{Logs: logs, Truncated: truncated, Coverage: coverage}, nil
}

// readTimestampedLogs removes the API's timestamp prefix before applying the
// existing byte cap. ReadSlice bounds memory even for very long log lines.
func readTimestampedLogs(dst *bytes.Buffer, src io.Reader, limit int64, coverage *LogCoverage) error {
	reader := bufio.NewReader(src)
	lineStart := true
	for int64(dst.Len()) < limit {
		line, err := reader.ReadSlice('\n')
		if lineStart {
			if prefix, rest, found := bytes.Cut(line, []byte(" ")); found {
				if stamp, parseErr := time.Parse(time.RFC3339Nano, string(prefix)); parseErr == nil {
					line = rest
					// The sentinel byte used to detect truncation is not returned.
					if len(line) > 0 && int64(dst.Len()) < limit-1 {
						if coverage.FirstTimestamp == nil {
							coverage.FirstTimestamp = &stamp
						}
						coverage.LastTimestamp = &stamp
					}
				}
			}
		}

		remaining := limit - int64(dst.Len())
		if int64(len(line)) > remaining {
			line = line[:remaining]
		}
		dst.Write(line)
		if !errors.Is(err, bufio.ErrBufferFull) && err != nil {
			return err
		}
		lineStart = err == nil
	}
	return nil
}
