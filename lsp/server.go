package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  interface{}      `json:"result,omitempty"`
	Error   *rpcError        `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server est un serveur LSP sur un flux (stdio en pratique).
type Server struct {
	in       *bufio.Reader
	out      io.Writer
	mu       sync.Mutex
	docs     map[string]string
	shutdown bool
}

// NewServer crée un serveur lisant r et écrivant w.
func NewServer(r io.Reader, w io.Writer) *Server {
	return &Server{in: bufio.NewReader(r), out: w, docs: map[string]string{}}
}

func (s *Server) read() (*message, error) {
	length := -1
	for {
		line, err := s.in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(k, "Content-Length") {
			length, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(s.in, buf); err != nil {
		return nil, err
	}
	var m message
	if err := json.Unmarshal(buf, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Server) write(m *message) {
	m.JSONRPC = "2.0"
	body, err := json.Marshal(m)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

// reply répond à une requête ; un résultat nil devient `null`.
func (s *Server) reply(id *json.RawMessage, result interface{}) {
	if result == nil {
		result = json.RawMessage("null")
	}
	s.write(&message{ID: id, Result: result})
}

func (s *Server) notify(method string, params interface{}) {
	b, _ := json.Marshal(params)
	s.write(&message{Method: method, Params: b})
}

func (s *Server) publish(uri, src string) {
	s.notify("textDocument/publishDiagnostics", map[string]interface{}{
		"uri": uri, "diagnostics": Diagnostics(src),
	})
}

// Run traite les messages jusqu'à `exit` ou fin de flux. Renvoie le code de
// sortie voulu par la spécification (0 si shutdown préalable, sinon 1).
func (s *Server) Run() int {
	for {
		m, err := s.read()
		if err != nil {
			return 1
		}
		if code, stop := s.handle(m); stop {
			return code
		}
	}
}

type docRef struct {
	TextDocument struct {
		URI  string `json:"uri"`
		Text string `json:"text"`
	} `json:"textDocument"`
}

func (s *Server) handle(m *message) (int, bool) {
	switch m.Method {
	case "initialize":
		s.reply(m.ID, map[string]interface{}{
			"capabilities": map[string]interface{}{
				"textDocumentSync":   1, // full
				"completionProvider": map[string]interface{}{},
			},
			"serverInfo": map[string]string{"name": "zix-lsp"},
		})
	case "initialized":
	case "shutdown":
		s.shutdown = true
		s.reply(m.ID, nil)
	case "exit":
		if s.shutdown {
			return 0, true
		}
		return 1, true
	case "textDocument/didOpen":
		var p docRef
		if json.Unmarshal(m.Params, &p) == nil {
			s.docs[p.TextDocument.URI] = p.TextDocument.Text
			s.publish(p.TextDocument.URI, p.TextDocument.Text)
		}
	case "textDocument/didChange":
		var p struct {
			docRef
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if json.Unmarshal(m.Params, &p) == nil && len(p.ContentChanges) > 0 {
			txt := p.ContentChanges[len(p.ContentChanges)-1].Text
			s.docs[p.TextDocument.URI] = txt
			s.publish(p.TextDocument.URI, txt)
		}
	case "textDocument/didClose":
		var p docRef
		if json.Unmarshal(m.Params, &p) == nil {
			delete(s.docs, p.TextDocument.URI)
			s.notify("textDocument/publishDiagnostics", map[string]interface{}{
				"uri": p.TextDocument.URI, "diagnostics": []Diagnostic{},
			})
		}
	case "textDocument/completion":
		var p docRef
		_ = json.Unmarshal(m.Params, &p)
		s.reply(m.ID, Completions(s.docs[p.TextDocument.URI]))
	default:
		if m.ID != nil {
			s.write(&message{ID: m.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + m.Method}})
		}
	}
	return 0, false
}
