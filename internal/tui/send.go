package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http/cookiejar"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/core"
	"github.com/d0mkaaa/gopull/internal/curlparse"
	"github.com/d0mkaaa/gopull/internal/plugins"
	"github.com/d0mkaaa/gopull/internal/store"
	"github.com/d0mkaaa/gopull/internal/tests"
)

var errHeaderTimeout = errors.New("header timeout")

type sendConfig struct {
	env     core.Env
	timeout time.Duration
	plugins *plugins.Runner
	jar     *cookiejar.Jar
}

func (m Model) sendConfig() sendConfig {
	return sendConfig{
		env:     core.Env{Values: m.envVars, SecretKeys: m.envSecrets},
		timeout: m.timeout,
		plugins: m.plugins,
		jar:     m.cookieJar,
	}
}

func (c sendConfig) timeoutFor(req store.Request) time.Duration {
	if req.Options.TimeoutSecs > 0 {
		return time.Duration(req.Options.TimeoutSecs) * time.Second
	}
	return c.timeout
}

func (c sendConfig) run(ctx context.Context, req store.Request) (*core.RunResult, error) {
	return core.RunRequest(ctx, req, c.env, core.RunOptions{Plugins: c.plugins, Jar: c.jar})
}

func (m Model) doSend() (tea.Model, tea.Cmd) {
	if m.response.loading {
		return m, nil
	}
	m = m.stopStream()
	m.response = m.response.SetLoading(true)
	m.status = ""

	req := m.editor.BuildRequest()
	if curlparse.LooksLikeCurl(req.URL) {
		if parsed, err := curlparse.Parse(req.URL); err == nil {
			m.editor = m.editor.Load(&parsed, m.editor.collectionID)
			req = m.editor.BuildRequest()
		}
	}

	cfg := m.sendConfig()
	timeout := cfg.timeoutFor(req)
	ctx, cancel := context.WithCancelCause(context.Background())
	headerDeadline := time.AfterFunc(timeout, func() { cancel(errHeaderTimeout) })
	m.sendSeq++
	m.sendCancel = func() { cancel(context.Canceled) }
	seq := m.sendSeq

	return m, tea.Batch(m.spin.Tick, func() tea.Msg {
		run, err := cfg.run(ctx, req)
		if errors.Is(context.Cause(ctx), errHeaderTimeout) {
			err = fmt.Errorf("no response within %s: %w", timeout, context.DeadlineExceeded)
		}
		if err == nil && run.Response.Stream != nil && headerDeadline.Stop() {
			resp := run.Response
			return streamReadyMsg{
				seq:        seq,
				stream:     resp.Stream,
				start:      resp.StartTime,
				statusCode: resp.StatusCode,
				status:     resp.Status,
				headers:    resp.Headers,
			}
		}
		headerDeadline.Stop()
		cancel(context.Canceled)
		if err != nil {
			var logs []string
			if run != nil {
				logs = run.PluginLogs
			}
			return responseMsg{seq: seq, err: err, pluginLogs: logs}
		}
		resp := run.Response
		if resp.Stream != nil {
			resp.Stream.Close()
			return responseMsg{seq: seq, err: fmt.Errorf("no response within %s: %w", timeout, context.DeadlineExceeded)}
		}
		timing := resp.Timing
		return responseMsg{
			seq:        seq,
			r:          buildResult(resp.Body, resp.Headers, resp.Status, resp.StatusCode, resp.Elapsed, &timing),
			rawBody:    resp.Body,
			envUpdates: run.EnvUpdates,
			pluginLogs: run.PluginLogs,
		}
	})
}

func (m Model) stopStream() Model {
	if m.activeStream != nil {
		m.activeStream.Close()
		m.activeStream = nil
	}
	if m.sendCancel != nil {
		m.sendCancel()
		m.sendCancel = nil
	}
	return m
}

func (m Model) runTests(code int, body []byte, rawHeaders string, elapsed time.Duration) Model {
	script := m.editor.TestsScript()
	if script == "" {
		return m
	}
	res := tests.Run(script, code, body, rawHeaders, elapsed)
	m.response = m.response.SetTestRows(buildTestRows(res))
	return m.mergeEnvVars(res.EnvUpdates)
}

func (m Model) onResponse(msg responseMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.sendSeq {
		return m, nil
	}
	m.sendCancel = nil
	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
			m.response = m.response.SetLoading(false)
			return m.withStatus("request cancelled")
		}
		m.response = m.response.SetError(msg.err)
		return m, nil
	}
	if m.maxDisplayBytes > 0 && msg.r.size > m.maxDisplayBytes {
		m.response = m.response.SetTooLarge(msg.r)
	} else {
		m.response = m.response.SetResult(msg.r)
	}
	historyCmd := appendHistoryCmd(m.store, msg.r, m.editor)
	m = m.runTests(msg.r.code, msg.rawBody, msg.r.rawHeaders, msg.r.elapsed)
	m = m.mergeEnvVars(msg.envUpdates)
	m.editor = m.editor.SetEnvVars(m.envVars)
	if len(msg.pluginLogs) == 0 {
		return m, historyCmd
	}
	next, statusCmd := m.withStatus(msg.pluginLogs[len(msg.pluginLogs)-1])
	return next, tea.Batch(historyCmd, statusCmd)
}

func (m Model) onStreamReady(msg streamReadyMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.sendSeq {
		msg.stream.Close()
		return m, nil
	}
	if m.sendCancel == nil {
		msg.stream.Close()
		m.response = m.response.SetLoading(false)
		return m.withStatus("request cancelled")
	}
	m.activeStream = msg.stream
	m.response = m.response.SetLoading(false)
	m.response.streaming = true
	m.response.streamCode = msg.statusCode
	m.response.streamStatus = msg.status
	m.response.streamHdrs = msg.headers
	m.response.streamStart = msg.start
	return m, streamLinesCmd(msg)
}

func (m Model) onStreamDone(msg streamDoneMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.sendSeq {
		return m, nil
	}
	m = m.stopStream()
	m.response = m.response.FinalizeStream(msg.elapsed, msg.body, msg.headers.Get("Content-Type"))
	var historyCmd tea.Cmd
	if m.response.result != nil {
		historyCmd = appendHistoryCmd(m.store, m.response.result, m.editor)
	}
	if m.editor.TestsScript() != "" {
		m = m.runTests(msg.code, msg.body, formatHeaders(msg.headers), msg.elapsed)
		m.editor = m.editor.SetEnvVars(m.envVars)
	}
	return m, historyCmd
}

func (m Model) onRunCollection(msg runCollectionMsg) (tea.Model, tea.Cmd) {
	for _, c := range m.sidebar.Collections() {
		if c.ID != msg.collID {
			continue
		}
		m.runner = newRunner(c).SetSize(m.paneContentWidth(m.responsePaneWidth()), m.contentHeight())
		m.overlay = overlayRunner
		if len(m.runner.order) == 0 {
			return m, nil
		}
		m.runner.running = true
		return m, runRequestCmd(c, m.runner.order, 0, m.sendConfig())
	}
	return m, nil
}

func (m Model) onRunnerResult(msg runnerResultMsg) (tea.Model, tea.Cmd) {
	m.runner = m.runner.SetResult(msg.idx, msg.result)
	if next := msg.idx + 1; next < len(m.runner.order) {
		return m, runRequestCmd(m.runner.collection, m.runner.order, next, m.sendConfig())
	}
	m.runner.running = false
	m.runner.done = true
	return m, nil
}

func appendHistoryCmd(st *store.Store, r *result, ed EditorModel) tea.Cmd {
	if r == nil {
		return nil
	}
	req := ed.BuildRequest()
	body := r.plainBody
	if len(body) > 100*1024 {
		body = body[:100*1024]
	}
	entry := store.HistoryEntry{
		Request: store.HistReq{
			Method:   req.Method,
			URL:      req.URL,
			Headers:  make(map[string]string),
			Query:    req.Query,
			Path:     req.Path,
			Body:     req.Body.Raw,
			BodyMode: req.Body.Mode,
			Auth:     req.Auth,
			Options:  req.Options,
			Tests:    req.Tests,
		},
		Response: store.HistResp{
			StatusCode:  r.code,
			ElapsedMs:   r.elapsed.Milliseconds(),
			SizeBytes:   r.size,
			Body:        body,
			ContentType: r.contentType,
		},
	}
	for _, h := range req.Headers {
		if h.Enabled {
			entry.Request.Headers[h.Key] = h.Value
		}
	}
	return func() tea.Msg {
		_ = st.AppendHistory(entry)
		return historyWrittenMsg{}
	}
}

func runRequestCmd(c *store.Collection, order []string, idx int, cfg sendConfig) tea.Cmd {
	if idx < 0 || idx >= len(order) {
		return nil
	}
	reqID := order[idx]
	req := c.Requests[reqID]
	if req == nil {
		return func() tea.Msg {
			return runnerResultMsg{idx: idx, result: runnerResult{name: reqID, done: true, err: "not found"}}
		}
	}
	collectionReq := *req
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.timeoutFor(collectionReq))
		defer cancel()
		start := time.Now()
		run, err := cfg.run(ctx, collectionReq)
		elapsed := time.Since(start)
		rr := runnerResult{name: collectionReq.Name, done: true, elapsed: elapsed}
		if err != nil {
			rr.err = err.Error()
			return runnerResultMsg{idx: idx, result: rr}
		}
		resp := run.Response
		if resp.Stream != nil {
			resp.Stream.Close()
		}
		rr.code = resp.StatusCode
		if collectionReq.Tests != "" {
			res := tests.Run(collectionReq.Tests, resp.StatusCode, resp.Body, formatHeaders(resp.Headers), elapsed)
			for _, a := range res.Assertions {
				if a.Pass {
					rr.pass++
				} else {
					rr.fail++
				}
			}
		}
		return runnerResultMsg{idx: idx, result: rr}
	}
}

func streamLinesCmd(ready streamReadyMsg) tea.Cmd {
	body := ready.stream
	scanner := bufio.NewScanner(body)
	var accumulated []byte
	var readLine func() tea.Msg
	readLine = func() tea.Msg {
		if !scanner.Scan() {
			body.Close()
			return streamDoneMsg{
				seq:     ready.seq,
				elapsed: time.Since(ready.start),
				code:    ready.statusCode,
				status:  ready.status,
				headers: ready.headers,
				body:    accumulated,
			}
		}
		line := scanner.Text()
		accumulated = append(accumulated, []byte(line+"\n")...)
		return streamLineMsg{seq: ready.seq, line: line, next: readLine}
	}
	return readLine
}
